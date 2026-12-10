package app

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
	"gennix/internal/release"
)

// LocalRelease is the NixOS release the configuration builds with: the
// channel <nixpkgs> points at (nixos-26.11.937.dd3cfcafd316). "" when it is
// not a published release (a flake, a nixpkgs checkout).
func (a *App) LocalRelease(ctx context.Context) string {
	if p := a.nixpkgsPath(ctx); p != "" {
		return release.Local(p)
	}
	return ""
}

// nixpkgsPath: the <nixpkgs> a channel configuration builds with ("" for flakes).
func (a *App) nixpkgsPath(ctx context.Context) string {
	t := a.Target(ctx)
	if t.Kind == "flake" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "nix-instantiate", append([]string{"--find-file", "nixpkgs"}, t.BuildArgs()...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// nixosCode is the NixOS code (a nixpkgs folder) the configuration builds
// with: a flake's own nixpkgs, else <nixpkgs> as the configuration sees it.
func (a *App) nixosCode(ctx context.Context) string {
	if a.Nixpkgs != "" {
		return a.Nixpkgs
	}
	if a.SystemConfig != "" && a.Target(ctx).Kind == "flake" {
		np, _ := evalString(ctx, a.Target(ctx), "{ sys }: toString sys.pkgs.path")
		return np
	}
	if a.SystemConfig != "" {
		return a.nixpkgsPath(ctx)
	}
	out, err := exec.CommandContext(ctx, "nix-instantiate", "--find-file", "nixpkgs").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// SyncCatalogues makes the package and option catalogues match the release
// the configuration builds with, downloading that release's catalogues
// when they differ. Without internet (or for a flake) it changes nothing and
// says why in note. changed: the catalogues were replaced (reload them).
func (a *App) SyncCatalogues(ctx context.Context) (changed bool, note string) {
	local := a.LocalRelease(ctx)
	if local == "" {
		return false, ""
	}
	if pkgindex.Release(a.Channel) == local && optindex.Release(a.Channel) == local {
		return false, ""
	}
	base := release.URL(local)
	ix, err := pkgindex.UpdateFrom(ctx, a.Channel, base)
	if err == nil {
		var ox *optindex.Index
		if ox, err = optindex.UpdateFrom(ctx, a.Channel, base); err == nil {
			a.catMu.Lock()
			oldIx, oldOpts := a.ix, a.opts
			a.ix, a.opts, a.ownFor, a.withOwn = ix, ox, "", nil
			a.catMu.Unlock()
			oldIx.Close()
			oldOpts.Close()
			return true, "catalogues updated to " + local + ", the release your channel is on"
		}
	}
	have := pkgindex.Release(a.Channel)
	if have == "" {
		have = "an earlier download"
	}
	return false, fmt.Sprintf("catalogues are from %s, your channel is %s; they update when online", have, local)
}

// UseCatalogues sets the catalogues instead of loading them (tests, and a
// UI that already has them).
func (a *App) UseCatalogues(ix *pkgindex.Index, ox *optindex.Index) {
	a.catMu.Lock()
	defer a.catMu.Unlock()
	a.ix, a.opts, a.ownFor, a.withOwn = ix, ox, a.SystemConfig, ox
}
