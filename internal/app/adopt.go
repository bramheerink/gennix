package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"

	"gennix/internal/configs"
	"gennix/internal/deploy"
	"gennix/internal/nixedit"
	"gennix/internal/nixos"
	"gennix/internal/nixsrc"
	"gennix/internal/remote"
	"gennix/internal/workspace"
)

// Adopt creates a new named configuration from another configuration (a
// directory, a .nix file, github:owner/repo or a git URL) and makes it fit
// this machine: this machine's hardware settings, host name and
// system.stateVersion, and your own user. The running system does not change.
//
// Unless trust is set (a person who has just read what it does, in the TUI),
// the copy is marked as not reviewed and nothing evaluates its code until a
// person allows it with Trust: evaluating Nix code can read files on this
// machine and send them anywhere.
func (a *App) adopt(ctx context.Context, store *configs.Store, src, name, host string, trust bool) (string, error) {
	// from another machine (root@host:/etc/nixos): it is that machine's own
	// configuration, so it is not made to fit this one, and it is deployed
	// there
	target, rpath, fromMachine := remoteSource(src)
	if fromMachine && a.Agent {
		return "", fmt.Errorf("an agent cannot take over another machine's configuration over SSH; ask the user to run: gennix adopt %s %s", src, name)
	}
	var dir, label string
	var err error
	if fromMachine {
		if dir, err = fetchRemote(ctx, target, rpath); err != nil {
			return "", err
		}
		defer os.RemoveAll(filepath.Dir(dir))
		label = src
	} else if dir, label, err = resolveSource(ctx, src); err != nil {
		return "", err
	}
	entries, host, err := entryFiles(dir, host)
	if err != nil {
		return "", err
	}
	// what to copy: the whole flake or directory, or the single file
	root := dir
	mainRel := ""
	if st, err := os.Stat(root); err == nil && st.IsDir() {
		if mainRel, err = filepath.Rel(root, entries[0]); err != nil || strings.HasPrefix(mainRel, "..") {
			return "", fmt.Errorf("the main file %s is outside %s", entries[0], root)
		}
	}
	from := "adopted from " + label
	if host != "" {
		from += " (machine " + host + ")"
	}
	unreviewed := label
	if trust {
		unreviewed = ""
	}
	c, err := store.NewFromSource(name, root, mainRel, host, from, unreviewed)
	if err != nil {
		return "", err
	}
	a.Select(c)
	if fromMachine {
		return a.adoptedFromMachine(ctx, store, c, target, from)
	}

	var done, notes []string
	write := func(what string, f func() (*nixedit.Plan, error)) {
		p, err := f()
		switch {
		case err != nil:
			notes = append(notes, "could not "+what+": "+err.Error())
		case p != nil:
			if err := p.Write(); err != nil {
				notes = append(notes, "could not "+what+": "+err.Error())
				return
			}
			done = append(done, what)
		}
	}

	// 1. this machine's hardware settings instead of theirs
	hw, err := exec.CommandContext(ctx, "nixos-generate-config", "--show-hardware-config").Output()
	if err != nil {
		notes = append(notes, "could not detect this machine's hardware (nixos-generate-config); its hardware settings were kept")
	} else {
		replaced := false
		if files, err := nixsrc.Tree(a.SystemConfig); err == nil {
			for _, f := range files {
				if filepath.Base(f.Path) == "hardware-configuration.nix" && strings.HasPrefix(f.Path, a.Dir()+"/") {
					if err := os.WriteFile(f.Path, hw, 0o644); err == nil {
						rel, _ := filepath.Rel(a.Dir(), f.Path)
						done = append(done, "replaced their hardware settings with this machine's ("+rel+")")
						replaced = true
					}
				}
			}
		}
		if !replaced {
			hwPath := filepath.Join(filepath.Dir(a.SystemConfig), "hardware-configuration.nix")
			if err := os.WriteFile(hwPath, hw, 0o644); err == nil {
				write("add this machine's hardware settings (hardware-configuration.nix)", func() (*nixedit.Plan, error) {
					return nixedit.AddImport(a.SystemConfig, "./hardware-configuration.nix")
				})
			}
		}
	}

	// 2. this machine's identity: host name and stateVersion
	if me, err := os.Hostname(); err == nil {
		write("set the host name to this machine's ("+me+")", func() (*nixedit.Plan, error) { return nixedit.Set(a.SystemConfig, "networking.hostName", me) })
	}
	if sv := deploy.RunningStateVersion(); sv != "" {
		write("keep this machine's system.stateVersion ("+sv+")", func() (*nixedit.Plan, error) { return nixedit.Set(a.SystemConfig, "system.stateVersion", sv) })
	}

	// 3. you must be able to log in
	if u, err := user.Current(); err == nil {
		has := false
		for p := range a.ConfigValues() {
			if strings.HasPrefix(p, "users.users."+u.Username+".") {
				has = true
			}
		}
		if !has {
			write("add you ("+u.Username+") as an administrator, so you can still log in", func() (*nixedit.Plan, error) {
				return nixedit.SetExpr(a.SystemConfig, nixsrc.RenderPath([]string{"users", "users", u.Username}), `{ isNormalUser = true; extraGroups = [ "wheel" "networkmanager" ]; }`)
			})
		}
		if v, ok := a.ConfigValues()["users.mutableUsers"]; ok && strings.TrimSpace(v.Value) == "false" {
			notes = append(notes, "users.mutableUsers = false: your current password would not carry over; give "+u.Username+" a password option or set users.mutableUsers back to true (Advanced)")
		}
	}

	// 4. hardware profiles that came with it
	in := readConfig([]string{a.SystemConfig})
	for _, e := range in.external {
		if isHardwareProfile(e) {
			notes = append(notes, "it imports the hardware profile "+oneLine(e, 70)+"; remove it if it does not match your machine")
		}
	}
	if err := workspace.Commit(a.Dir(), "Make it fit this machine: hardware, host name, stateVersion, user"); err != nil {
		// the copy is adopted, but its adjustments are not a version yet
		return "", fmt.Errorf("configuration %s was adopted, but adjusting it is incomplete: %v.\nThe adjustments are in the files but not in its history: check and record them with gennix -c %s save, or throw them away with gennix -c %s discard", name, err, name, name)
	}

	// 5. does it work here?
	var b strings.Builder
	fmt.Fprintf(&b, "Created configuration %q, %s, and selected it.\n", c.Name, from)
	for _, d := range done {
		b.WriteString("  ✓ " + d + "\n")
	}
	for _, n := range notes {
		b.WriteString("  ! " + n + "\n")
	}
	b.WriteString(SecretsNote(c.Secrets))
	b.WriteString(PlainSecretsNote(c.Main(), c.Dir))
	if c.Untrusted != "" {
		b.WriteString("\nIts Nix code has NOT been run: nothing checks or builds it until you allow that.\n")
		fmt.Fprintf(&b, "Review it with: gennix inspect %s\nthen allow it with: gennix -c %s trust (or key T in the TUI)\n", c.Dir, c.Name)
		return b.String(), nil
	}
	b.WriteString("\nChecking it on this machine…\n")
	res, err := nixos.Check(ctx, a.Target(ctx), nil)
	if err == nil {
		err = res.Err()
	}
	if err != nil {
		fmt.Fprintf(&b, "%v\n\nThe configuration was kept so you can fix it (gennix overview, gennix explain);\nnothing on your system changed.\n", a.explainErr(ctx, err))
		return b.String(), nil
	}
	b.WriteString("  ✓ it evaluates on this machine.\n\nNothing on your system changed. Next:\n")
	b.WriteString("  gennix inspect " + c.Dir + "    review it once more\n")
	b.WriteString("  gennix vm                     try it in a throwaway VM\n")
	b.WriteString("  gennix apply                  deploy it (with the automatic way back)\n")
	return b.String(), nil
}

// Select makes c the configuration that the App works on.
func (a *App) Select(c configs.Config) {
	a.mu.Lock()
	defer a.mu.Unlock()
	// under catMu: Options reads SystemConfig to build the own-options layer
	a.catMu.Lock()
	defer a.catMu.Unlock()
	a.SystemConfig, a.ConfigName, a.Root, a.Host, a.Untrusted = c.Main(), c.Name, c.Dir, c.Host, c.Untrusted
	a.Remote, a.RemoteNixpkgs = remote.Target(c.Target), c.Nixpkgs
	a.opts, a.withOwn, a.ownFor = nil, nil, ""
}

// Trust records that a person reviewed the adopted configuration and allows
// gennix to evaluate it, then checks it. Never offered to agents.
func (a *App) Trust(ctx context.Context, store *configs.Store) (string, error) {
	if a.Untrusted == "" {
		return fmt.Sprintf("Configuration %s is already allowed.\n", a.ConfigName), nil
	}
	if err := store.SetUntrusted(a.ConfigName, ""); err != nil {
		return "", err
	}
	from := a.Untrusted
	a.catMu.Lock()
	a.Untrusted = ""
	a.withOwn, a.ownFor = nil, "" // its own options can be read now
	a.catMu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "Configuration %s (from %s) is allowed. Checking it on this machine…\n", a.ConfigName, from)
	res, err := nixos.Check(ctx, a.Target(ctx), nil)
	if err == nil {
		err = res.Err()
	}
	if err != nil {
		fmt.Fprintf(&b, "%v\n\nFix it with gennix overview / explain / set; nothing on your system changed.\n", a.explainErr(ctx, err))
		return b.String(), nil
	}
	b.WriteString("  ✓ it evaluates on this machine. Try it with gennix vm; deploy with gennix apply.\n")
	return b.String(), nil
}

// SetHome switches between the System and the Home layer. It waits for a
// running preview or change, which read the layer.
func (a *App) SetHome(home bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Home = home
}
