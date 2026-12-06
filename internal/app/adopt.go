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
	"gennix/internal/workspace"
)

// Adopt creates a new named configuration from another configuration (a
// directory, a .nix file, github:owner/repo or a git URL) and makes it fit
// this machine: this machine's hardware settings, host name and
// system.stateVersion, and your own user. The running system does not change.
func (a *App) Adopt(ctx context.Context, store *configs.Store, src, name, host string) (string, error) {
	dir, label, err := resolveSource(ctx, src)
	if err != nil {
		return "", err
	}
	entries, host, err := entryFiles(dir, host)
	if err != nil {
		return "", err
	}
	// what to copy: the whole flake, the directory, or the single file
	root := dir
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		root = dir
	}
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
	c, err := store.NewFromSource(name, root, mainRel, host, from)
	if err != nil {
		return "", err
	}
	a.SystemConfig, a.ConfigName, a.Root, a.Host, a.opts, a.withOwn, a.ownFor = c.Main(), c.Name, c.Dir, c.Host, nil, nil, ""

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
	if sv := deploy.CurrentStateVersion(nixos.ConfigPath()); sv != "" {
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
				return nixedit.SetExpr(a.SystemConfig, "users.users."+u.Username, `{ isNormalUser = true; extraGroups = [ "wheel" "networkmanager" ]; }`)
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
		notes = append(notes, "recording the version failed: "+err.Error())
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
