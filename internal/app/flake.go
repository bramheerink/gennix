package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"

	"gennix/internal/nixedit"
	"gennix/internal/nixexpr"
	"gennix/internal/nixos"
	"gennix/internal/nixsrc"
	"gennix/internal/workspace"
)

// localize maps a file Nix reports back to the user's own file. For flakes Nix
// evaluates a copy in the store (/nix/store/…-source/<config>/file.nix).
func (a *App) localize(p string) string {
	if !strings.HasPrefix(p, "/nix/store/") {
		return p
	}
	i := strings.Index(p, "-source/")
	if i < 0 {
		return p
	}
	rel := p[i+len("-source/"):]
	if t := a.Target(context.Background()); t.Kind == "flake" && !strings.HasPrefix(t.Flake, "path:") {
		// the flake source is the whole store repository (~/nixos)
		if cand := filepath.Join(filepath.Dir(a.Dir()), rel); fileExists(cand) {
			return cand
		}
	}
	if cand := filepath.Join(a.Dir(), rel); fileExists(cand) {
		return cand
	}
	return p
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// flakeInput turns a download into a flake input URL (unpacked, not a flake).
func flakeInput(f nixsrc.Fetch) string {
	u := f.URL
	switch f.Fn {
	case "fetchTarball":
		return u
	case "fetchGit":
		if strings.HasPrefix(u, "https://github.com/") {
			repo := strings.TrimSuffix(strings.TrimPrefix(u, "https://github.com/"), ".git")
			ref := "github:" + repo
			switch {
			case f.Rev != "":
				ref += "/" + f.Rev
			case f.Ref != "":
				ref += "/" + f.Ref
			}
			return ref
		}
		ref := "git+" + u
		var q []string
		if f.Ref != "" {
			q = append(q, "ref="+f.Ref)
		}
		if f.Rev != "" {
			q = append(q, "rev="+f.Rev)
		}
		if len(q) > 0 {
			ref += "?" + strings.Join(q, "&")
		}
		return ref
	}
	return ""
}

// channelRevision is the exact nixpkgs revision of the channel, so the flake
// pins the very same NixOS.
func channelRevision(nixpkgs string) (string, error) {
	args := []string{"--eval", "-E", "toString <nixpkgs>"}
	if nixpkgs != "" {
		args = append(args, "-I", "nixpkgs="+nixpkgs)
	}
	out, err := exec.Command("nix-instantiate", args...).Output()
	if err != nil {
		return "", err
	}
	dir := strings.Trim(strings.TrimSpace(string(out)), `"`)
	rev, err := os.ReadFile(filepath.Join(dir, ".git-revision"))
	if err != nil {
		return "", fmt.Errorf("the channel has no .git-revision, so its exact version is unknown")
	}
	return strings.TrimSpace(string(rev)), nil
}

const flakeTemplate = `{
  description = "NixOS configuration %[1]s, managed with gennix";

  inputs = {
    # the exact NixOS version this configuration was converted from
    nixpkgs.url = "github:NixOS/nixpkgs/%[2]s";
%[3]s  };

  outputs =
    { nixpkgs, ... }@inputs:
    {
      nixosConfigurations.%[4]s = nixpkgs.lib.nixosSystem {
        specialArgs = { inherit inputs; };
        modules = [
          ./configuration.nix
          { nixpkgs.hostPlatform = nixpkgs.lib.mkDefault %[5]s; }
        ];
      };
    };
}
`

// FlakeInit converts a channel configuration to a flake that pins the exact
// same nixpkgs revision. Downloads in let blocks (builtins.fetchGit /
// fetchTarball without a pinned revision, which flakes refuse) become locked
// flake inputs. It then checks that every setting still has the same value,
// and rolls everything back if anything differs or fails.
func (a *App) FlakeInit(ctx context.Context) (string, error) {
	if err := a.writable(); err != nil {
		return "", err
	}
	if fileExists(filepath.Join(a.Dir(), "flake.nix")) {
		return "", fmt.Errorf("configuration %s already is a flake", a.ConfigName)
	}
	defer a.lockEdits()()

	// 1. what the configuration evaluates to now
	paths := a.userPaths()
	before, err := nixos.ProbeOptions(ctx, a.Target(ctx), paths, a.userFiles())
	if err != nil {
		return "", fmt.Errorf("the configuration does not evaluate as it is; fix that first:\n%v", a.explainErr(ctx, err))
	}
	rev, err := channelRevision(a.Nixpkgs)
	if err != nil {
		return "", err
	}
	platform, err := hostSystem(ctx)
	if err != nil {
		return "", err
	}

	// 2. rewrite downloads into flake inputs
	files, err := nixsrc.Tree(a.SystemConfig)
	if err != nil {
		return "", err
	}
	orig := map[string][]byte{}
	var inputs, converted []string
	host := ""
	for _, f := range files {
		if rel, err := filepath.Rel(a.Dir(), f.Path); err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		for _, b := range f.Bindings {
			if b.Path == "networking.hostName" && b.Kind == nixsrc.Literal {
				if h, ok := nixexpr.Unquote(b.Value); ok {
					host = h
				}
			}
		}
		if len(f.Fetches) == 0 {
			continue
		}
		if !f.HasFormals {
			return "", fmt.Errorf("%s downloads code but is not a module function; convert it by hand", f.Path)
		}
		src := slices.Clone(f.Src)
		type ed struct {
			s, e uint
			t    string
		}
		var eds []ed
		for _, fe := range f.Fetches {
			url := flakeInput(fe)
			if !nixexpr.Ident(fe.Name) {
				return "", fmt.Errorf("%s:%d: the download is named %s; only plain names can become flake inputs", f.Path, fe.Line, fe.Name)
			}
			if url == "" {
				return "", fmt.Errorf("%s:%d: cannot convert this download to a flake input", f.Path, fe.Line)
			}
			inputs = append(inputs, fmt.Sprintf("    %s = {\n      url = %s;\n      flake = false;\n    };\n", fe.Name, nixexpr.Quote(url)))
			converted = append(converted, fmt.Sprintf("%s (%s:%d) → flake input %s", fe.Name, filepath.Base(f.Path), fe.Line, url))
			eds = append(eds, ed{fe.Start, fe.End, "inputs." + fe.Name})
		}
		if !slices.Contains(f.Formals, "inputs") {
			eds = append(eds, ed{f.FormalsOpen + 1, f.FormalsOpen + 1, " inputs,"})
		}
		sort.Slice(eds, func(i, j int) bool { return eds[i].s > eds[j].s })
		for _, e := range eds {
			src = append(src[:e.s], append([]byte(e.t), src[e.e:]...)...)
		}
		if nf, err := nixsrc.ParseBytes(f.Path, src); err != nil || nf.HasError {
			return "", fmt.Errorf("internal error: converting %s would produce invalid Nix; nothing was changed", f.Path)
		}
		if err := nixedit.WriteFile(f.Path, src); err != nil {
			for p, b := range orig {
				nixedit.WriteFile(p, b)
			}
			return "", err
		}
		orig[f.Path] = f.Src
	}
	if host == "" {
		host, _ = os.Hostname()
	}
	flakePath := filepath.Join(a.Dir(), "flake.nix")
	lockPath := filepath.Join(a.Dir(), "flake.lock")
	rollback := func() {
		for p, b := range orig {
			nixedit.WriteFile(p, b)
		}
		os.Remove(flakePath)
		os.Remove(lockPath)
		a.Host = ""
	}
	flake := fmt.Sprintf(flakeTemplate, a.ConfigName, rev, strings.Join(inputs, ""), nixsrc.RenderPath([]string{host}), nixexpr.Quote(platform))
	if err := nixedit.WriteFile(flakePath, []byte(flake)); err != nil {
		rollback()
		return "", err
	}

	// 3. lock the inputs (downloads them once)
	ref := workspace.FlakeRef(a.Dir())
	lock := exec.CommandContext(ctx, "nix", "--extra-experimental-features", "nix-command flakes", "flake", "lock", ref)
	if out, err := lock.CombinedOutput(); err != nil {
		rollback()
		return "", fmt.Errorf("locking the flake inputs failed, nothing was changed:\n%s", strings.TrimSpace(string(out)))
	}
	workspace.FlakeRef(a.Dir()) // stage flake.lock too
	a.Host = host

	// 4. the same settings must give the same values
	after, err := nixos.ProbeOptions(ctx, a.Target(ctx), paths, a.userFiles())
	if err != nil {
		e := a.explainErr(ctx, err)
		rollback()
		return "", fmt.Errorf("the flake does not evaluate, so nothing was changed:\n%v", e)
	}
	var diffs []string
	for i := range before.Options {
		if i >= len(after.Options) {
			break
		}
		b, x := before.Options[i], after.Options[i]
		if !b.Found || !x.Found || val(b.Value) == val(x.Value) {
			continue
		}
		name := strings.Join(paths[i], ".")
		if gone, added, isPkgs := pkgDiff(val(b.Value), val(x.Value)); isPkgs {
			if len(gone)+len(added) > 0 {
				diffs = append(diffs, fmt.Sprintf("%s: missing %v, extra %v", name, gone, added))
			}
			continue
		}
		diffs = append(diffs, fmt.Sprintf("%s: %s → %s", name, clip(val(b.Value)), clip(val(x.Value))))
	}
	if len(diffs) > 0 {
		rollback()
		return "", fmt.Errorf("as a flake, %d setting(s) would get a different value, so nothing was changed:\n  %s",
			len(diffs), strings.Join(diffs, "\n  "))
	}
	if res, err := nixos.Check(ctx, a.Target(ctx), paths); err != nil || res.Err() != nil {
		if err == nil {
			err = res.Err()
		}
		e := a.explainErr(ctx, err)
		rollback()
		return "", fmt.Errorf("the flake does not evaluate completely, so nothing was changed:\n%v", e)
	}
	if err := workspace.Commit(a.Dir(), "Convert to a flake (nixpkgs pinned to "+rev[:12]+")"); err != nil {
		rollback()
		return "", fmt.Errorf("%v, so nothing was changed", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Configuration %q is now a flake (host %q).\n", a.ConfigName, host)
	fmt.Fprintf(&b, "  nixpkgs is pinned to %s, the exact version of your channel.\n", rev[:12])
	for _, c := range converted {
		b.WriteString("  " + c + "\n")
	}
	fmt.Fprintf(&b, "  ✓ all %d settings have the same value as before, and the whole system evaluates.\n", len(paths))
	b.WriteString("\nEverything works as before: set, pkg, verify, vm and apply now use the flake.\n")
	b.WriteString("Update NixOS and the inputs later with: gennix flake update\n")
	return b.String(), nil
}

func val(p *string) string {
	if p == nil {
		return "(none)"
	}
	return *p
}

// FlakeUpdate updates the flake inputs (newer NixOS and other inputs), checks
// the result, and keeps the old lock file if anything fails.
func (a *App) FlakeUpdate(ctx context.Context) (string, error) {
	if !fileExists(filepath.Join(a.Dir(), "flake.nix")) {
		return "", fmt.Errorf("configuration %s is not a flake (convert it with: gennix flake init)", a.ConfigName)
	}
	if err := a.writable(); err != nil {
		return "", err
	}
	defer a.lockEdits()()
	lockPath := filepath.Join(a.Dir(), "flake.lock")
	old, _ := os.ReadFile(lockPath)
	cmd := exec.CommandContext(ctx, "nix", "--extra-experimental-features", "nix-command flakes", "flake", "update", "--flake", workspace.FlakeRef(a.Dir()))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("updating failed:\n%s", strings.TrimSpace(string(out)))
	}
	if res, err := nixos.Check(ctx, a.Target(ctx), a.userPaths()); err != nil || res.Err() != nil {
		if err == nil {
			err = res.Err()
		}
		e := a.explainErr(ctx, err)
		if old == nil {
			os.Remove(lockPath)
		} else {
			nixedit.WriteFile(lockPath, old)
		}
		return "", fmt.Errorf("with the updated inputs the configuration does not evaluate, so the update was undone:\n%v", e)
	}
	if err := workspace.Commit(a.Dir(), "Update flake inputs"); err != nil {
		if old == nil {
			os.Remove(lockPath)
		} else {
			nixedit.WriteFile(lockPath, old)
		}
		return "", fmt.Errorf("%v, so the update was undone", err)
	}
	return strings.TrimSpace(string(out)) + "\n✓ updated and verified. Try it with gennix vm, deploy with gennix apply.\n", nil
}

var drvRe = regexp.MustCompile(`<derivation ([^>]+)>`)

// pkgDiff compares two package lists by package name. Packages that carry
// the NixOS version in their name (nixos-version, manuals, …) legitimately
// change when only the version label differs, so they are ignored.
func pkgDiff(a, b string) (gone, added []string, isPkgs bool) {
	if !strings.HasPrefix(a, "[ <derivation") || !strings.HasPrefix(b, "[ <derivation") {
		return nil, nil, false
	}
	count := func(s string) map[string]int {
		m := map[string]int{}
		for _, x := range drvRe.FindAllStringSubmatch(s, -1) {
			if !strings.HasPrefix(x[1], "nixos-") {
				m[x[1]]++
			}
		}
		return m
	}
	ca, cb := count(a), count(b)
	for n, k := range ca {
		if cb[n] < k {
			gone = append(gone, n)
		}
	}
	for n, k := range cb {
		if ca[n] < k {
			added = append(added, n)
		}
	}
	sort.Strings(gone)
	sort.Strings(added)
	return gone, added, true
}

func clip(s string) string {
	if r := []rune(s); len(r) > 120 {
		return string(r[:119]) + "…"
	}
	return s
}

// hostSystem: the Nix system of this machine (x86_64-linux), as Nix itself
// names it; without Nix, from the processor gennix runs on.
func hostSystem(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "nix-instantiate", "--eval", "--json", "-E", "builtins.currentSystem").Output()
	var s string
	if err == nil && json.Unmarshal(out, &s) == nil && strings.HasSuffix(s, "-linux") {
		return s, nil
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64", "386": "i686", "riscv64": "riscv64",
		"ppc64le": "powerpc64le", "loong64": "loongarch64", "arm": "armv7l"}[runtime.GOARCH]
	if arch == "" {
		return "", fmt.Errorf("cannot tell which Nix system this machine is (%s); nothing was changed", runtime.GOARCH)
	}
	return arch + "-linux", nil
}
