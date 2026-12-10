// Package remote runs gennix's root steps on another machine over SSH, as
// root with a key (docs/REMOTE.md). Every call is its own, fresh connection:
// no connection sharing (ControlMaster), so "keep" can only arrive when the
// new system still lets the administrator in.
package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Target is where a configuration is deployed: "" (this machine) or
// root@host.
type Target string

// valid: user@host, host a name, IPv4/IPv6 address or Tailscale name; no
// options, no spaces, no shell characters.
var valid = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}@([A-Za-z0-9][A-Za-z0-9.-]{0,252}|\[[0-9A-Fa-f:.]+\])$`)

// Parse checks a target typed by a person. "local" and "" mean this machine.
func Parse(s string) (Target, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "local" || s == "this" {
		return "", nil
	}
	if !strings.Contains(s, "@") {
		s = "root@" + s
	}
	if !valid.MatchString(s) {
		return "", fmt.Errorf("%q is not a machine to deploy to; write root@<host name or address>, e.g. root@nuc or root@192.168.1.20", s)
	}
	if !strings.HasPrefix(s, "root@") {
		return "", fmt.Errorf("gennix deploys to another machine as root (%s is not root): give the administrator's key to root on that machine (users.users.root.openssh.authorizedKeys.keys) and use root@%s", s, s[strings.Index(s, "@")+1:])
	}
	return Target(s), nil
}

// Host is the machine's name or address without the user.
func (t Target) Host() string {
	_, h, _ := strings.Cut(string(t), "@")
	return strings.Trim(h, "[]")
}

// extraOpts: NIX_SSHOPTS, the options Nix's own SSH store uses (the same
// variable, so nix copy and gennix reach the machine the same way).
func extraOpts() []string { return strings.Fields(os.Getenv("NIX_SSHOPTS")) }

// Options for every connection: never ask (the TUI owns the terminal; a host
// key that is new or changed is refused, never accepted silently), notice a
// dead connection within ~15 s, and no shared connection.
func (t Target) args(extra ...string) []string {
	a := append([]string{"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=5", "-o", "ServerAliveCountMax=3",
		"-o", "ControlMaster=no", "-o", "ControlPath=none",
	}, extraOpts()...)
	a = append(a, extra...)
	return append(a, "--", string(t))
}

// Quote makes s one word for the remote shell.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Command builds the ssh command that runs argv on the machine (each argument
// quoted, so scripts and paths arrive unchanged).
func (t Target) Command(ctx context.Context, argv ...string) *exec.Cmd {
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = Quote(a)
	}
	return exec.CommandContext(ctx, "ssh", append(t.args(), strings.Join(q, " "))...)
}

// Script runs a bash script as root on the machine with args, and returns
// its output. A failure includes what the script or ssh said.
func (t Target) Script(ctx context.Context, script string, args ...string) ([]byte, error) {
	cmd := t.Command(ctx, append([]string{"bash", "-c", script, "gennix"}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err != nil {
		return out.Bytes(), t.explain(err, errb.String())
	}
	return out.Bytes(), nil
}

// Stream is Script with the output going to w as it comes; it returns the
// script's exit code (255: ssh itself failed, the message is in w).
func (t Target) Stream(ctx context.Context, w io.Writer, bash, script string, args ...string) (int, error) {
	cmd := t.Command(ctx, append([]string{bash, "-c", script}, args...)...)
	cmd.Stdout, cmd.Stderr = w, w
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	return 0, err
}

// Reachable checks that root can log in with a key, quickly.
func (t Target) Reachable(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	_, err := t.Script(ctx, "true")
	return err
}

// explain turns ssh's errors into what to do about them.
func (t Target) explain(err error, stderr string) error {
	s := strings.TrimSpace(stderr)
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 255 {
		if s == "" {
			return err
		}
		return fmt.Errorf("%v: %s", err, lastLines(s, 6))
	}
	switch {
	case strings.Contains(s, "Host key verification failed"), strings.Contains(s, "No ED25519 host key is known"), strings.Contains(s, "host key for"):
		return fmt.Errorf("cannot reach %s: its SSH host key is not known here yet (or it changed). gennix never accepts a host key by itself.\n"+
			"Connect once yourself and check the fingerprint: ssh %s", t, t)
	case strings.Contains(s, "Permission denied"):
		return fmt.Errorf("%s did not accept a key from this computer. Put your public key in that machine's configuration as\n"+
			"users.users.root.openssh.authorizedKeys.keys (and deploy it there once), or load the key: ssh-add", t)
	case strings.Contains(s, "Could not resolve"), strings.Contains(s, "Name or service not known"):
		return fmt.Errorf("cannot find the machine %q (no such name on the network)", t.Host())
	case strings.Contains(s, "timed out"), strings.Contains(s, "No route to host"), strings.Contains(s, "Connection refused"), strings.Contains(s, "Network is unreachable"):
		return fmt.Errorf("cannot reach %s (%s): is it on and on the network, and is SSH running there?", t, lastLines(s, 1))
	}
	return fmt.Errorf("ssh %s failed: %s", t, lastLines(s, 4))
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
