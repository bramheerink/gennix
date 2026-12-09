package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"

	"gennix/internal/nixedit"
	"gennix/internal/nixexpr"
	"gennix/internal/nixos"
	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
	"gennix/internal/workspace"
)

// The Home layer: Home Manager settings for one user (programs, dotfiles,
// user services), kept in home.nix next to configuration.nix and imported as
// home-manager.users.<user> = import ./home.nix. With App.Home set, the same
// actions (set, unset, pkg, search, info, categories) work on that layer.

func (a *App) homeFile() string { return filepath.Join(a.Dir(), "home.nix") }

// HasHome reports whether the configuration has the Home layer set up.
func (a *App) HasHome() bool { return a.SystemConfig != "" && fileExists(a.homeFile()) }

// homeUser is the user whose Home Manager settings home.nix holds.
func (a *App) homeUser() string {
	if files, err := nixsrc.Tree(a.SystemConfig); err == nil {
		for _, f := range files {
			for _, b := range f.Bindings {
				if len(b.Segs) == 3 && b.Segs[0] == "home-manager" && b.Segs[1] == "users" && strings.Contains(b.Value, "home.nix") {
					return b.Segs[2]
				}
			}
		}
	}
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}

// HomeUser is the user of the Home layer ("" when it is not set up).
func (a *App) HomeUser() string {
	if !a.HasHome() {
		return ""
	}
	return a.homeUser()
}

// editRoot is the file the active layer edits.
func (a *App) editRoot() string {
	if a.Home {
		return a.homeFile()
	}
	return a.SystemConfig
}

// layerPrefix is where the active layer's options live in the system.
func (a *App) layerPrefix() []string {
	if a.Home {
		return []string{"home-manager", "users", a.homeUser()}
	}
	return nil
}

func (a *App) layerOptions(ctx context.Context) (*optindex.Index, error) {
	if a.Home {
		return a.HomeOptions(ctx)
	}
	return a.Options(ctx)
}

// HomeOptions is the catalogue of Home Manager options, from the
// configuration's own Home Manager version (one evaluation of about 3 s,
// cached until Home Manager or the flake lock changes).
func (a *App) HomeOptions(ctx context.Context) (*optindex.Index, error) {
	if !a.HasHome() {
		return nil, fmt.Errorf("Home Manager is not set up for configuration %s; set it up with: gennix home init", a.ConfigName)
	}
	h := sha256.New()
	if b, err := os.ReadFile(filepath.Join(a.Dir(), "flake.lock")); err == nil {
		h.Write(b)
	}
	if files, err := nixsrc.Tree(a.SystemConfig); err == nil {
		for _, f := range files {
			for _, l := range strings.Split(string(f.Src), "\n") {
				if strings.Contains(l, "home-manager") {
					h.Write([]byte(l))
				}
			}
		}
	}
	key := fmt.Sprintf("%x", h.Sum(nil))[:16]
	a.cacheMu.Lock()
	if a.homeIdx != nil && a.homeKey == key {
		x := a.homeIdx
		a.cacheMu.Unlock()
		return x, nil
	}
	a.cacheMu.Unlock()
	cacheDir, _ := os.UserCacheDir()
	cache := filepath.Join(cacheDir, "gennix", "home-options-"+key+".json")
	var raw []nixos.OwnOption
	if b, err := os.ReadFile(cache); err != nil || json.Unmarshal(b, &raw) != nil {
		if raw, err = nixos.HomeOptions(ctx, a.Target(ctx)); err != nil {
			return nil, a.explainErr(ctx, err)
		}
		if b, err := json.Marshal(raw); err == nil {
			os.MkdirAll(filepath.Dir(cache), 0o755)
			os.WriteFile(cache, b, 0o644)
		}
	}
	opts := make([]optindex.Option, 0, len(raw))
	for _, o := range raw {
		opt := optindex.Option{Name: o.Name, Type: o.Type, ReadOnly: o.ReadOnly, Source: "home"}
		if o.Description != nil {
			opt.Desc = *o.Description
		}
		if o.Default != nil {
			opt.Default = *o.Default
		}
		opts = append(opts, opt)
	}
	x := optindex.FromOptions(a.Channel, opts)
	a.cacheMu.Lock()
	a.homeIdx, a.homeKey = x, key
	a.cacheMu.Unlock()
	return x, nil
}

func evalString(ctx context.Context, t nixos.Target, script string) (string, error) {
	out, err := nixos.RunScript(ctx, t, []byte(script))
	if err != nil {
		return "", err
	}
	var s string
	return s, json.Unmarshal(out, &s)
}

const homeTemplate = `# Home Manager settings for %[1]s: your own programs, dotfiles and user
# services. Managed with gennix (gennix home …); editing by hand is fine too.
{ config, pkgs, ... }:

{
  home.packages = with pkgs; [ ];

  # The Home Manager release these settings started with. Like
  # system.stateVersion, do not change it.
  home.stateVersion = %[2]s;
}
`

// HomeInit sets up Home Manager for user: the Home Manager release that
// matches the system's NixOS release (a pinned download for a channel
// configuration, a flake input for a flake), a home.nix, and the NixOS
// settings that connect them. Everything is verified and rolled back on failure.
func (a *App) HomeInit(ctx context.Context, userName string) (string, error) {
	if err := a.writable(); err != nil {
		return "", err
	}
	if a.HasHome() {
		return "", fmt.Errorf("Home Manager is already set up (home.nix exists)")
	}
	if userName == "" {
		if u, err := user.Current(); err == nil {
			userName = u.Username
		}
	}
	defer a.lockEdits()()

	t := a.Target(ctx)
	release, err := evalString(ctx, t, "{ sys }: sys.pkgs.lib.trivial.release")
	if err != nil {
		return "", a.explainErr(ctx, err)
	}
	branch := "release-" + release
	// unstable (nixos-unstable, version suffix "pre…") has no release branch yet
	if suffix, err := evalString(ctx, t, "{ sys }: sys.pkgs.lib.trivial.versionSuffix"); err == nil && strings.HasPrefix(strings.TrimPrefix(suffix, "."), "pre") {
		branch = "master"
	}

	// remember everything we touch, to roll back
	saved := map[string][]byte{}
	save := func(p string) {
		if _, ok := saved[p]; !ok {
			b, _ := os.ReadFile(p)
			saved[p] = b
		}
	}
	created := []string{a.homeFile()}
	rollback := func() {
		for p, b := range saved {
			if b == nil {
				os.Remove(p)
			} else {
				nixedit.WriteFile(p, b)
			}
		}
		for _, p := range created {
			os.Remove(p)
		}
	}
	apply := func(p *nixedit.Plan, err error) error {
		if err != nil {
			return err
		}
		if p == nil {
			return nil
		}
		save(p.File)
		return p.Write()
	}

	var importExpr string
	flake := filepath.Join(a.Dir(), "flake.nix")
	if t.Kind == "flake" {
		save(flake)
		save(filepath.Join(a.Dir(), "flake.lock"))
		if err := apply(nixedit.InsertInto(flake, []string{"inputs"}, fmt.Sprintf(
			"home-manager = {\n      url = %s;\n      inputs.nixpkgs.follows = \"nixpkgs\";\n    };", nixexpr.Quote("github:nix-community/home-manager/"+branch)))); err != nil {
			return "", fmt.Errorf("could not add Home Manager to flake.nix: %w", err)
		}
		importExpr = "inputs.home-manager.nixosModules.home-manager"
		if f, err := nixsrc.Parse(a.SystemConfig); err == nil && f.HasFormals && !slices.Contains(f.Formals, "inputs") {
			save(a.SystemConfig)
			src := append(append(append([]byte(nil), f.Src[:f.FormalsOpen+1]...), " inputs,"...), f.Src[f.FormalsOpen+1:]...)
			if err := nixedit.WriteFile(a.SystemConfig, src); err != nil {
				rollback()
				return "", err
			}
		}
	} else {
		url := "https://github.com/nix-community/home-manager/archive/" + branch + ".tar.gz"
		out, err := exec.CommandContext(ctx, "nix-prefetch-url", "--unpack", url).Output()
		if err != nil {
			return "", fmt.Errorf("downloading Home Manager %s failed: %w", branch, err)
		}
		importExpr = fmt.Sprintf("\"${builtins.fetchTarball { url = %s; sha256 = %s; }}/nixos\"", nixexpr.Quote(url), nixexpr.Quote(strings.TrimSpace(string(out))))
	}

	if err := nixedit.WriteFile(a.homeFile(), []byte(fmt.Sprintf(homeTemplate, userName, nixexpr.Quote(release)))); err != nil {
		rollback()
		return "", err
	}
	steps := []func() (*nixedit.Plan, error){
		func() (*nixedit.Plan, error) { return nixedit.AddImport(a.SystemConfig, importExpr) },
		func() (*nixedit.Plan, error) {
			return nixedit.SetExpr(a.SystemConfig, "home-manager.useGlobalPkgs", "true")
		},
		func() (*nixedit.Plan, error) {
			return nixedit.SetExpr(a.SystemConfig, "home-manager.useUserPackages", "true")
		},
		func() (*nixedit.Plan, error) {
			return nixedit.SetExpr(a.SystemConfig, nixsrc.RenderPath([]string{"home-manager", "users", userName}), "import ./home.nix")
		},
	}
	for _, s := range steps {
		if err := apply(s()); err != nil {
			rollback()
			return "", fmt.Errorf("setting up Home Manager failed, nothing was changed: %w", err)
		}
	}
	if t.Kind == "flake" {
		lock := exec.CommandContext(ctx, "nix", "--extra-experimental-features", "nix-command flakes", "flake", "lock", workspace.FlakeRef(a.Dir()))
		if out, err := lock.CombinedOutput(); err != nil {
			rollback()
			return "", fmt.Errorf("locking Home Manager failed, nothing was changed:\n%s", strings.TrimSpace(string(out)))
		}
	}
	res, err := nixos.Check(ctx, a.Target(ctx), nil)
	if err == nil {
		err = res.Err()
	}
	if err != nil {
		e := a.explainErr(ctx, err)
		rollback()
		return "", fmt.Errorf("with Home Manager the configuration does not evaluate, so nothing was changed:\n%v", e)
	}
	if err := workspace.Commit(a.Dir(), "Set up Home Manager ("+branch+") for "+userName); err != nil {
		rollback()
		return "", fmt.Errorf("%v, so nothing was changed", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Home Manager (%s, matching NixOS %s) is set up for %s.\n", branch, release, userName)
	b.WriteString("  Your own settings live in home.nix; the system settings stay in configuration.nix.\n")
	b.WriteString("  ✓ verified: the whole system, including your home, evaluates.\n\n")
	b.WriteString("Try:\n")
	b.WriteString("  gennix home option search git          what can be set up for you\n")
	b.WriteString("  gennix home set programs.git.enable true\n")
	b.WriteString("  gennix home pkg add htop               install a program just for you\n")
	b.WriteString("  In the TUI: press H to switch between System and Home.\n")
	return b.String(), nil
}

func (a *App) layerName() string {
	if a.Home {
		return "Home Manager"
	}
	return "NixOS"
}
