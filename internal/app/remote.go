package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"gennix/internal/configs"
	"gennix/internal/deploy"
	"gennix/internal/release"
	"gennix/internal/remote"
)

// SetTarget makes the selected configuration deploy to another machine
// (root@host) or, with "local", to this one again. The machine must be
// reachable as root with a key: that is checked now, not at the first deploy.
func (a *App) SetTarget(ctx context.Context, store *configs.Store, target string) (string, error) {
	if a.ConfigName == "" || a.ConfigName == "system" || a.Dir() == "" {
		return "", fmt.Errorf("choose a configuration first: gennix -c <name> target …")
	}
	if a.Agent {
		return "", fmt.Errorf("an agent cannot change where a configuration is deployed; ask the user")
	}
	t, err := remote.Parse(target)
	if err != nil {
		return "", err
	}
	if t == "" {
		if err := store.SetTarget(a.ConfigName, ""); err != nil {
			return "", err
		}
		a.Remote, a.RemoteNixpkgs = "", ""
		return fmt.Sprintf("Configuration %s is deployed to this machine again.\n", a.ConfigName), nil
	}
	m, err := deploy.RemoteMachine(ctx, t, nil)
	if err != nil {
		return "", err
	}
	if err := store.SetTarget(a.ConfigName, string(t)); err != nil {
		return "", err
	}
	a.Remote, a.RemoteNixpkgs = t, ""
	var b strings.Builder
	fmt.Fprintf(&b, "Configuration %s is now deployed to %s (gennix apply builds it here and activates it there).\n", a.ConfigName, t)
	fmt.Fprintf(&b, "  ✓ root can log in there with your key\n")
	if name, ver := deploy.ParseRevision(m.Revision); name != "" {
		fmt.Fprintf(&b, "  running there: configuration %q (version %s)\n", name, ver)
	}
	note, err := a.MachineCode(ctx, store, m)
	if err != nil {
		fmt.Fprintf(&b, "  ! %v\n", err)
	} else if note != "" {
		fmt.Fprintf(&b, "  ✓ %s\n", note)
	}
	return b.String(), nil
}

// MachineCode makes a channel configuration that is deployed to m build with
// m's own NixOS release (root's channel there), not with this computer's:
// otherwise deploying would quietly move that machine to another release.
// The release is downloaded from releases.nixos.org by its name; the code is
// never copied from the machine, so a machine cannot make this computer run
// code of its choosing. A flake pins its NixOS code itself: nothing to do.
func (a *App) MachineCode(ctx context.Context, store *configs.Store, m *deploy.Machine) (string, error) {
	if a.Remote == "" || a.Target(ctx).Kind == "flake" {
		return "", nil
	}
	rel := m.ChannelRelease
	if rel == "" {
		return "", fmt.Errorf("%s follows no NixOS release channel that gennix recognizes (root's channel %q); "+
			"gennix cannot tell which NixOS code to build with. Use a flake, or set the channel there: nix-channel --add https://channels.nixos.org/nixos-<version> nixos && nix-channel --update",
			m.Where(), m.Channel)
	}
	old := release.Find(a.RemoteNixpkgs)
	if old != "" {
		if _, err := os.Stat(a.RemoteNixpkgs); err == nil {
			if old == rel {
				return "", nil
			}
			// never quietly back: an update that was kept while the channel
			// there could not follow (or a channel set back by hand)
			if laterRelease(old, rel) {
				return fmt.Sprintf("root's channel on %s (%s) is older than what this configuration was last built with (%s); gennix keeps building with %s. Point the channel there at it with: gennix update",
					m.Where(), rel, old, old), nil
			}
		}
	}
	url := release.URL(rel)
	if url == "" {
		return "", fmt.Errorf("unknown release %s", rel)
	}
	p, err := fetchRelease(ctx, url, rel)
	if err != nil {
		return "", err
	}
	if err := a.UseRemoteNixpkgs(ctx, store, p); err != nil {
		return "", err
	}
	if old != "" && old != rel {
		return fmt.Sprintf("%s's channel moved from %s to %s; building with that", m.Where(), old, rel), nil
	}
	return fmt.Sprintf("builds with %s's own NixOS release (%s)", m.Where(), rel), nil
}

// laterRelease: release a comes after b (a later build of the same version,
// or a later version).
func laterRelease(a, b string) bool {
	va, vb := release.Version(a), release.Version(b)
	if va == "" || vb == "" {
		return false
	}
	if va != vb {
		return versionLess(vb, va)
	}
	return release.Newer(a, b)
}

// versionLess compares NixOS versions such as 26.11 and 27.05.
func versionLess(a, b string) bool {
	pa, pb := strings.SplitN(a, ".", 2), strings.SplitN(b, ".", 2)
	for i := 0; i < 2 && i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return false
}

// UseRemoteNixpkgs makes the selected configuration build with p (a NixOS
// release downloaded for the machine it is deployed to) from now on, and
// keeps p from the garbage collector while it does.
func (a *App) UseRemoteNixpkgs(ctx context.Context, store *configs.Store, p string) error {
	roots := filepath.Join(store.Root, ".gennix-roots")
	if err := os.MkdirAll(roots, 0o755); err == nil {
		exec.CommandContext(ctx, "nix-store", "--realise", "--add-root", filepath.Join(roots, a.ConfigName+"-nixpkgs"), p).Run()
	}
	if err := store.SetNixpkgs(a.ConfigName, p); err != nil {
		return err
	}
	// not a.mu: an update calls this while it holds the edit lock (HoldEdits)
	a.cacheMu.Lock()
	a.RemoteNixpkgs = p
	a.cacheMu.Unlock()
	return nil
}

// remoteSource recognizes root@host:/path.
func remoteSource(src string) (remote.Target, string, bool) {
	who, path, ok := strings.Cut(src, ":")
	if !ok || !strings.Contains(who, "@") || !strings.HasPrefix(path, "/") {
		return "", "", false
	}
	t, err := remote.Parse(who)
	if err != nil || t == "" {
		return "", "", false
	}
	return t, path, true
}

// MaxRemoteConfig bounds what adopting from a machine copies.
const MaxRemoteConfig = 64 << 20

// fetchRemote copies a configuration folder from a machine: regular files
// only (no symbolic links, no .git, no file over 5 MB), into a new temporary
// folder. It returns the copy.
func fetchRemote(ctx context.Context, t remote.Target, path string) (string, error) {
	tmp, err := os.MkdirTemp("", "gennix-adopt-")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(tmp, "config")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	const script = `cd "$1" 2>/dev/null || { echo "gennix: $1 is not a folder on this machine" >&2; exit 3; }
[ -e configuration.nix ] || [ -e flake.nix ] || { echo "gennix: $1 has no configuration.nix or flake.nix" >&2; exit 3; }
find . -path ./.git -prune -o -path ./result -prune -o -type f -size -5M -print0 | tar --null -T - -cf -`
	cmd := t.Command(ctx, "bash", "-c", script, "gennix", path)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var errb strings.Builder
	cmd.Stderr = &errb
	untar := exec.CommandContext(ctx, "tar", "-x", "-C", dir, "--no-same-owner", "--no-same-permissions", "--no-overwrite-dir")
	untar.Stdin = &limited{r: out, n: MaxRemoteConfig}
	var uerr strings.Builder
	untar.Stderr = &uerr
	if err := cmd.Start(); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	uErr := untar.Run()
	if uErr != nil {
		cmd.Process.Kill() // nobody reads what it sends any more
	}
	if err := cmd.Wait(); err != nil {
		os.RemoveAll(tmp)
		if s := strings.TrimSpace(errb.String()); strings.HasPrefix(s, "gennix: ") {
			return "", fmt.Errorf("%s", strings.TrimPrefix(s, "gennix: "))
		}
		if _, rerr := t.Script(ctx, "true"); rerr != nil {
			return "", rerr
		}
		return "", fmt.Errorf("copying %s from %s failed: %s", path, t.Host(), strings.TrimSpace(errb.String()))
	}
	if uErr != nil {
		os.RemoveAll(tmp)
		return "", fmt.Errorf("copying %s from %s failed: %s", path, t.Host(), strings.TrimSpace(uerr.String()))
	}
	return dir, nil
}

// limited fails (instead of quietly stopping) after n bytes.
type limited struct {
	r interface{ Read([]byte) (int, error) }
	n int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, fmt.Errorf("the configuration is larger than %d MB", MaxRemoteConfig>>20)
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	k, err := l.r.Read(p)
	l.n -= int64(k)
	return k, err
}

// adoptedFromMachine finishes adopting a machine's own configuration: it is
// deployed to that machine, and builds with that machine's NixOS release.
func (a *App) adoptedFromMachine(ctx context.Context, store *configs.Store, c configs.Config, t remote.Target, from string) (string, error) {
	if err := store.SetTarget(c.Name, string(t)); err != nil {
		return "", err
	}
	a.Remote, a.RemoteNixpkgs = t, ""
	var b strings.Builder
	fmt.Fprintf(&b, "Created configuration %q, %s, and selected it.\n", c.Name, from)
	fmt.Fprintf(&b, "  ✓ it is deployed to %s (gennix apply builds it here and activates it there)\n", t)
	if m, err := deploy.RemoteMachine(ctx, t, nil); err != nil {
		fmt.Fprintf(&b, "  ! %v\n", err)
	} else if note, err := a.MachineCode(ctx, store, m); err != nil {
		fmt.Fprintf(&b, "  ! %v\n", err)
	} else if note != "" {
		fmt.Fprintf(&b, "  ✓ %s\n", note)
	}
	b.WriteString(SecretsNote(c.Secrets))
	b.WriteString(PlainSecretsNote(c.Main(), c.Dir))
	if c.Untrusted != "" {
		b.WriteString("\nIts Nix code has NOT been run: nothing checks or builds it until you allow that.\n")
		fmt.Fprintf(&b, "Review it with: gennix inspect %s\nthen allow it with: gennix -c %s trust (or key T in the TUI)\n", c.Dir, c.Name)
		return b.String(), nil
	}
	b.WriteString("\nNothing on " + t.Host() + " changed. Deploy it there with: gennix apply\n")
	return b.String(), nil
}
