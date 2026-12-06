// Package nixos queries the real system configuration through Nix evaluation:
// option docs from NixOS itself, the final value, and which files set it.
package nixos

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed explain.nix
var explainNix []byte

//go:embed check.nix
var checkNix []byte

// ConfigPath returns the system configuration: nixos-config from NIX_PATH,
// otherwise /etc/nixos/configuration.nix.
func ConfigPath() string {
	for _, e := range strings.Split(os.Getenv("NIX_PATH"), ":") {
		if v, ok := strings.CutPrefix(e, "nixos-config="); ok {
			return v
		}
	}
	return "/etc/nixos/configuration.nix"
}

type Option struct {
	Found       bool     `json:"found"`
	Option      string   `json:"option"`
	Description string   `json:"description"`
	Type        string   `json:"type"`
	Value       string   `json:"value"`
	Default     *string  `json:"default"`
	Files       []string `json:"files"`
}

func run(ctx context.Context, t Target, args ...string) ([]byte, error) {
	if err := t.Allowed(); err != nil {
		return nil, err
	}
	args = append(args, t.Args()...)
	cmd := exec.CommandContext(ctx, "nix-instantiate", args...)
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Msg: lastError(stderr.String(), err), Raw: stderr.String()}
	}
	return stdout.Bytes(), nil
}

// Explain evaluates the configuration and returns info on option.
func Explain(ctx context.Context, t Target, option string) (*Option, error) {
	dir, err := os.MkdirTemp("", "gennix-explain-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	ev := filepath.Join(dir, "explain.nix")
	if err := os.WriteFile(ev, explainNix, 0o644); err != nil {
		return nil, err
	}
	out, err := run(ctx, t, "--eval", "--strict", "--json", ev, "--argstr", "option", option)
	if err != nil {
		return nil, err
	}
	var o Option
	if err := json.Unmarshal(out, &o); err != nil {
		return nil, err
	}
	o.Description = cleanDoc(o.Description)
	return &o, nil
}

// Verify evaluates the complete system configuration up to the toplevel
// derivation (like nixos-rebuild dry-build, but without root and without
// building). Failed assertions are returned as an error.
func Verify(ctx context.Context, t Target) (drvPath string, took time.Duration, err error) {
	r, err := Check(ctx, t, nil)
	if err != nil {
		return "", 0, err
	}
	if err := r.Err(); err != nil {
		return "", r.Took, err
	}
	return r.DrvPath, r.Took, nil
}

var (
	roleRe = regexp.MustCompile("\\{[a-z]+\\}`([^`]*)`")
	ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
)

// cleanDoc strips NixOS markdown roles ({option}`x` -> x) and tidies whitespace.
func cleanDoc(s string) string {
	s = roleRe.ReplaceAllString(s, "$1")
	var paras []string
	for _, p := range strings.Split(s, "\n\n") {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			paras = append(paras, p)
		}
	}
	return strings.Join(paras, "\n\n")
}

// lastError extracts the last "error:" message from Nix's stderr; the trace
// before it is usually noise for an end user.
func lastError(stderr string, err error) string {
	lines := strings.Split(strings.TrimSpace(ansiRe.ReplaceAllString(stderr, "")), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "error:") {
			var out []string
			for _, l := range lines[i:] {
				if l = strings.TrimSpace(l); l != "" {
					out = append(out, l)
				}
			}
			return strings.Join(out, "\n")
		}
	}
	if len(lines) > 0 && lines[0] != "" {
		return strings.Join(lines, "\n")
	}
	return err.Error()
}

// Error is a failed Nix evaluation. Msg is the last error line; Raw is the
// complete output, for nixerr to explain.
type Error struct {
	Msg string
	Raw string
}

func (e *Error) Error() string { return e.Msg }
