// Package app holds the actions shared by the CLI, the TUI and the MCP server.
// They work on a named configuration (e.g. ~/nixos/<name>), never on the
// running system:
// every change is type-checked, written in place, verified by a full NixOS
// evaluation (rolled back on failure) and recorded as a new version.
//
// gennix is a config builder: build and test the configuration here, then
// deploy it onto the OS. Evaluation (package nixos) and deployment (the CLI's
// apply) are the only parts that depend on channels vs. flakes.
package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gennix/internal/apps"
	"gennix/internal/diff"
	"gennix/internal/nixedit"
	"gennix/internal/nixerr"
	"gennix/internal/nixexpr"
	"gennix/internal/nixos"
	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
	"gennix/internal/release"
	"gennix/internal/remote"
	"gennix/internal/workspace"
)

type App struct {
	Nixpkgs string // optional path for -I nixpkgs=...; empty = NIX_PATH
	Channel string
	// SystemConfig is the main file of the configuration being built, e.g.
	// ~/nixos/<name>/configuration.nix. ConfigName is its display name.
	SystemConfig string
	ConfigName   string
	Untrusted    string // the configuration was adopted from here and not reviewed: nothing evaluates it
	// DryRun: only show what would change, write nothing.
	DryRun bool
	// Advanced allows changing options that can lock you out or stop the machine from booting.
	Advanced bool
	// Agent: the changes come from an AI agent (MCP). It can never use
	// Advanced; refusals tell it to ask the user instead.
	Agent bool
	// ConfirmReadable: text typed into a setting needs the user's confirmation
	// (Change.Confirmed, or ReadableOK for one command), because every user
	// can read it (the setting confirm-readable).
	ConfirmReadable bool
	// ReadableOK: the user confirmed it for every change of this command.
	ReadableOK bool
	// Host is the nixosConfigurations entry of a flake configuration (detected when empty).
	Host string
	// Root is the configuration directory, when the main file is not directly in it.
	Root string
	// Home switches the actions to the Home Manager layer (home.nix).
	Home bool
	// Remote: the configuration is deployed to another machine (root@host)
	Remote remote.Target
	// RemoteNixpkgs: that machine's NixOS code, for a channel configuration
	// (copied from it, so the build is what that machine would build)
	RemoteNixpkgs string

	mu      sync.Mutex
	catMu   sync.Mutex // the catalogues: they can be replaced in the background
	ix      *pkgindex.Index
	opts    *optindex.Index
	withOwn *optindex.Index // opts plus the configuration's own options
	ownFor  string          // SystemConfig withOwn was built for
	deps    map[string]optindex.Deprecated
	homeIdx *optindex.Index
	homeKey string
	// lazy caches filled from background work: deps, homeIdx, hostFor
	cacheMu sync.Mutex
	hostFor map[string]string // flake reference -> the machine it builds for this host
}

// Dir is the configuration directory ("" when no configuration is selected).
func (a *App) Dir() string {
	if a.SystemConfig == "" {
		return ""
	}
	if a.Root != "" {
		return a.Root
	}
	return filepath.Dir(a.SystemConfig)
}

var errNoConfig = fmt.Errorf("no configuration selected; create one with: gennix new <name>, or pick one with: gennix use <name>")

// --- catalogues (packages and options) --------------------------------------

func (a *App) Index(ctx context.Context) (*pkgindex.Index, error) {
	a.catMu.Lock()
	defer a.catMu.Unlock()
	if a.ix == nil {
		ix, err := pkgindex.Ensure(ctx, a.Channel)
		if err != nil {
			return nil, fmt.Errorf("package catalogue: %w", err)
		}
		a.ix = ix
	}
	return a.ix, nil
}

// Options returns the option catalogue: every NixOS option, plus the options
// the configuration's own modules declare (category "Your Modules").
func (a *App) Options(ctx context.Context) (*optindex.Index, error) {
	a.catMu.Lock()
	defer a.catMu.Unlock()
	if a.opts == nil {
		ix, err := optindex.Ensure(ctx, a.Channel)
		if err != nil {
			// offline, or a release without a published catalogue: read the
			// options from the NixOS code the configuration builds with
			local, lerr := optindex.FromNixpkgs(ctx, a.Channel, a.nixosCode(ctx))
			if lerr != nil {
				return nil, fmt.Errorf("option catalogue: %w (and without it: %v)", err, lerr)
			}
			ix = local
		}
		a.opts = ix
	}
	if a.ownFor != a.SystemConfig {
		a.ownFor = a.SystemConfig
		a.withOwn = a.opts.WithExtra(a.ownOptions(ctx))
	}
	if a.withOwn != nil {
		return a.withOwn, nil
	}
	return a.opts, nil
}

// ownOptions extracts the options declared by the configuration's own
// modules. Only files that declare options are considered, and the result is
// cached by their content, so the evaluation (about 1.5 s) runs rarely.
func (a *App) ownOptions(ctx context.Context) []optindex.Option {
	if a.SystemConfig == "" {
		return nil
	}
	files, err := nixsrc.Tree(a.SystemConfig)
	if err != nil {
		return nil
	}
	h := sha256.New()
	for _, f := range files {
		if bytes.Contains(f.Src, []byte("mkOption")) || bytes.Contains(f.Src, []byte("mkEnableOption")) || bytes.Contains(f.Src, []byte("mkPackageOption")) {
			h.Write([]byte(f.Path))
			h.Write(f.Src)
		}
	}
	sum := fmt.Sprintf("%x", h.Sum(nil))[:16]
	if sum == fmt.Sprintf("%x", sha256.New().Sum(nil))[:16] {
		return nil // no file declares options
	}
	cacheDir, _ := os.UserCacheDir()
	cache := filepath.Join(cacheDir, "gennix", "own-options-"+sum+".json")
	var own []nixos.OwnOption
	if b, err := os.ReadFile(cache); err != nil || json.Unmarshal(b, &own) != nil {
		if own, err = nixos.OwnOptions(ctx, a.Target(ctx), a.Dir()); err != nil {
			return nil
		}
		if b, err := json.Marshal(own); err == nil {
			os.MkdirAll(filepath.Dir(cache), 0o755)
			os.WriteFile(cache, b, 0o644)
		}
	}
	out := make([]optindex.Option, 0, len(own))
	for _, o := range own {
		rel := ""
		if len(o.Declarations) > 0 {
			rel, _ = filepath.Rel(a.Dir(), o.Declarations[0])
		}
		opt := optindex.Option{Name: o.Name, Type: o.Type, ReadOnly: o.ReadOnly, Decl: rel, Source: "yours:" + rel}
		if o.Description != nil {
			opt.Desc = *o.Description
		}
		if o.Default != nil {
			opt.Default = *o.Default
		}
		out = append(out, opt)
	}
	return out
}

// deprecated looks up an option name NixOS no longer offers.
func (a *App) deprecated(ctx context.Context, name string) (optindex.Deprecated, bool) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	if a.deps == nil {
		// the NixOS code the configuration builds with: a flake's own nixpkgs,
		// not the channel; cached per code, so lists of two versions never mix
		np, key := a.Nixpkgs, a.Channel
		if np == "" && a.SystemConfig != "" && a.Target(ctx).Kind == "flake" {
			np = a.nixosCode(ctx)
		}
		if np != "" {
			sum := sha256.Sum256([]byte(np))
			key += "-" + hex.EncodeToString(sum[:6])
		}
		d, err := optindex.Deprecations(ctx, key, np)
		if err != nil {
			return optindex.Deprecated{}, false
		}
		a.deps = d
	}
	segs := nixsrc.SplitPath(name)
	for n := len(segs); n > 0; n-- {
		if d, ok := a.deps[strings.Join(segs[:n], ".")]; ok {
			return d, true
		}
	}
	return optindex.Deprecated{}, false
}

// Refresh re-downloads both catalogues.
func (a *App) Refresh(ctx context.Context) (string, error) {
	// the catalogues of the release the configuration builds with, when known
	base := release.ChannelBase + "/" + a.Channel
	if local := a.LocalRelease(ctx); local != "" {
		base = release.URL(local)
	}
	ix, err := pkgindex.UpdateFrom(ctx, a.Channel, base)
	if err != nil {
		return "", err
	}
	ox, err := optindex.UpdateFrom(ctx, a.Channel, base)
	if err != nil {
		return "", err
	}
	a.catMu.Lock()
	oldIx, oldOpts := a.ix, a.opts
	a.ix, a.opts, a.ownFor, a.withOwn = ix, ox, "", nil
	a.catMu.Unlock()
	oldIx.Close()
	oldOpts.Close()
	return fmt.Sprintf("Refreshed from %s: %d packages, %d options", strings.TrimPrefix(base, "https://"), len(ix.Pkgs), len(ox.Opts)), nil
}

// --- changes ------------------------------------------------------------------

// Change is one requested change to the configuration.
type Change struct {
	Option  string   `json:"option,omitempty"`
	Value   any      `json:"value,omitempty"`
	Unset   bool     `json:"unset,omitempty"`
	AddPkgs []string `json:"add_packages,omitempty"`
	RmPkgs  []string `json:"remove_packages,omitempty"`
	// Confirmed: the user agreed that the text in Value will be readable by
	// every user on the machine. Never read from JSON, so an agent cannot set it.
	Confirmed bool `json:"-"`
}

func (c Change) String() string {
	switch {
	case len(c.AddPkgs)+len(c.RmPkgs) > 0:
		var parts []string
		if len(c.AddPkgs) > 0 {
			parts = append(parts, "install "+strings.Join(c.AddPkgs, " "))
		}
		if len(c.RmPkgs) > 0 {
			parts = append(parts, "remove "+strings.Join(c.RmPkgs, " "))
		}
		return strings.Join(parts, ", ")
	case c.Unset:
		return "unset " + c.Option
	}
	return c.Option + " = " + nixexpr.Value(c.Value)
}

// Check validates a change against the catalogues, without touching any file.
// Check refuses a change that is not allowed or certainly wrong, and asks for
// confirmation of text that every user will be able to read.
func (a *App) Check(ctx context.Context, c Change) error {
	if err := a.check(ctx, c); err != nil {
		return err
	}
	return a.checkReadable(ctx, c)
}

func (a *App) check(ctx context.Context, c Change) error {
	// without the catalogue (offline, never downloaded) NixOS still checks
	// that the package exists when the change is verified
	var ix *pkgindex.Index
	if len(c.AddPkgs) > 0 {
		ix, _ = a.Index(ctx)
	}
	if ix != nil {
		for _, n := range c.AddPkgs {
			if _, ok := ix.Lookup(n); !ok {
				if s := a.hints(ctx).SuggestPackage(n); len(s) > 0 {
					return fmt.Errorf("there is no package called %s; did you mean %s? (gennix pkg search %s)", n, strings.Join(s, " or "), n)
				}
				return fmt.Errorf("%s is not in the package catalogue (%s); search with: gennix pkg search", n, a.Channel)
			}
		}
	}
	if c.Option == "" {
		return nil
	}
	if a.Agent && c.Option != "" {
		if why := optindex.AgentRestricted(c.Option); why != "" {
			return fmt.Errorf("%s: an agent cannot change this on its own: %s. Tell the user what you would change and why; they can make the change themselves with gennix set or in the TUI", c.Option, why)
		}
	}
	if c.Unset {
		return a.checkUnset(ctx, c.Option)
	}
	// turned off for security, even with Advanced (blocked.tsv)
	if b, ok := optindex.BlockOf(c.Option); ok && !b.Allows(c.Option, c.Value) {
		return fmt.Errorf("%s", b.Explain())
	}
	// a set of settings (a whole user, a submodule): every setting in it is
	// checked like a change of its own, so the same rules apply
	if m, ok := c.Value.(map[string]any); ok {
		if err := a.checkFields(ctx, c.Option, m, c.Confirmed); err != nil {
			return err
		}
	}
	if c.Option == "environment.systemPackages" || a.Home && c.Option == "home.packages" {
		return fmt.Errorf("use pkg add / pkg rm for packages")
	}
	ox, err := a.layerOptions(ctx)
	if err != nil {
		return err
	}
	o, ok := ox.Lookup(c.Option)
	if !ok {
		if p, ok := ox.LookupParent(c.Option); ok {
			// below an attribute set the catalogue does not describe: NixOS
			// checks it in the full evaluation that follows every change
			if self := (optindex.Option{Name: c.Option}); (self.Advanced() || p.Advanced()) && !a.Advanced {
				why := self.AdvancedWhy()
				if !self.Advanced() {
					why = p.AdvancedWhy()
				}
				return fmt.Errorf("%s is an Advanced setting: %s. %s", c.Option, why, a.advancedHow())
			}
			if err := notAModule(c, p); err != nil {
				return err
			}
			if bad, near := (optindex.Option{Name: c.Option, Type: "string"}).CheckChoice(c.Value); bad != "" && len(near) > 0 {
				return fmt.Errorf("%q is not a known value for %s; did you mean %s?", bad, c.Option, strings.Join(near, " or "))
			}
			return nil
		}
		if d, ok := a.deprecated(ctx, c.Option); ok {
			return fmt.Errorf("%s", d.Explain())
		}
		if s := a.hints(ctx).SuggestOption(c.Option); len(s) > 0 {
			return fmt.Errorf("%q is not a %s option; did you mean %s?", c.Option, a.layerName(), strings.Join(s, " or "))
		}
		return fmt.Errorf("%q is not a known %s option; search with: gennix option search <words>", c.Option, a.layerName())
	}
	// only adding such a group needs Advanced; keeping one you have does not
	if g := adminGroups(c); g != "" && !a.Advanced && !strings.Contains(a.ConfigValues()[c.Option].Value, strconv.Quote(g)) {
		return fmt.Errorf("%s: the group %s gives root rights. %s", c.Option, g, a.advancedHow())
	}
	if w := ox.SecretWarning(o); w != "" && !a.Advanced {
		return fmt.Errorf("%s: %s. %s", c.Option, w, a.advancedHow())
	}
	if o.Advanced() && !a.Advanced {
		return fmt.Errorf("%s is an Advanced setting: %s. %s", c.Option, o.AdvancedWhy(), a.advancedHow())
	}
	if err := notAModule(c, o); err != nil {
		return err
	}
	if o.Name == "boot.kernelPackages" {
		return a.checkKnown(ctx, o, c.Value) // one of the kernel sets
	}
	if d, ok := o.DomainOf(); ok && d.Name == "package" {
		return a.checkPackages(ctx, c.Option, c.Value)
	}
	if err := o.Validate(c.Value); err != nil {
		return err
	}
	if d, ok := o.DomainOf(); ok && d.Exhaustive {
		if err := a.checkKnown(ctx, o, c.Value); err != nil {
			return err
		}
	}
	// options with a known set of values (locales, time zones, keyboard …)
	if bad, near := o.CheckChoice(c.Value); bad != "" {
		if len(near) > 0 {
			return fmt.Errorf("%q is not a known value for %s; did you mean %s?", bad, c.Option, strings.Join(near, " or "))
		}
		return fmt.Errorf("%q is not a known value for %s (choose from the list in the TUI)", bad, c.Option)
	}
	return nil
}

func (a *App) plan(root string, c Change) ([]*nixedit.Plan, []string, error) {
	one := func(p *nixedit.Plan, err error) ([]*nixedit.Plan, []string, error) {
		if p == nil {
			return nil, nil, err
		}
		return []*nixedit.Plan{p}, nil, err
	}
	switch {
	case len(c.AddPkgs)+len(c.RmPkgs) > 0:
		var ps []*nixedit.Plan
		var notes []string
		var err error
		if a.Home {
			ps, notes, err = nixedit.EditPackagesAt(root, nixedit.HomePackages, c.AddPkgs, c.RmPkgs)
		} else {
			ps, notes, err = nixedit.EditPackages(root, c.AddPkgs, c.RmPkgs)
		}
		if len(c.AddPkgs) > 0 {
			for _, p := range ps {
				p.New = nixedit.EnsureArg(p.New, "pkgs") // with pkgs; [ … ] needs pkgs in scope
			}
		}
		return ps, notes, err
	case c.Unset:
		return one(nixedit.Unset(root, c.Option))
	}
	v, isPkg := a.packageValue(c)
	p, err := nixedit.Set(root, c.Option, v)
	if isPkg && p != nil {
		p.New = nixedit.EnsureArg(p.New, "pkgs") // pkgs.<name> needs pkgs in scope
	}
	return one(p, err)
}

// applyAll applies the changes one by one to the files under root (each plan
// sees the result of the previous one). It returns the original content of every
// touched file and the summaries. Files outside allowDir are never written.
// touch records which option path a change wrote, and into which file.
type touch struct {
	path  []string
	file  string
	unset bool
}

func applyAll(ctx context.Context, a *App, root, allowDir string, changes []Change) (map[string][]byte, []string, []string, []touch, error) {
	orig := map[string][]byte{}
	var summaries, notes []string
	var touches []touch
	for _, c := range changes {
		if err := a.Check(ctx, c); err != nil {
			return orig, nil, nil, nil, err
		}
	}
	// the settings of a new user (drive, website, …) become one block
	for _, c := range a.groupNewItems(changes) {
		ps, n, err := a.plan(root, c)
		notes = append(notes, n...)
		if err != nil {
			return orig, nil, nil, nil, fmt.Errorf("%s: %w", c, err)
		}
		for _, p := range ps {
			if rel, err := filepath.Rel(allowDir, p.File); err != nil || strings.HasPrefix(rel, "..") {
				return orig, nil, nil, nil, fmt.Errorf("%s lives outside %s; gennix only edits files inside the configuration", p.File, allowDir)
			}
			if _, ok := orig[p.File]; !ok {
				orig[p.File] = p.Old
			}
			if err := p.Write(); err != nil {
				return orig, nil, nil, nil, err
			}
			summaries = append(summaries, p.Summary)
			path := nixsrc.SplitPath(c.Option)
			if len(c.AddPkgs)+len(c.RmPkgs) > 0 {
				path = []string{"environment", "systemPackages"}
				if a.Home {
					path = nixedit.HomePackages
				}
			}
			path = append(a.layerPrefix(), path...)
			// only a file that adds something has to win; removals cannot "lose"
			addsHere := !c.Unset && (len(c.AddPkgs) > 0 && strings.Contains(p.Summary, "installed") || len(c.AddPkgs)+len(c.RmPkgs) == 0)
			touches = append(touches, touch{path: path, file: p.File, unset: !addsHere})
		}
	}
	return orig, summaries, notes, touches, nil
}

func diffFiles(orig map[string][]byte, base string) string {
	files := make([]string, 0, len(orig))
	for f := range orig {
		files = append(files, f)
	}
	sort.Strings(files)
	var b strings.Builder
	for _, f := range files {
		cur, _ := os.ReadFile(f)
		rel, _ := filepath.Rel(base, f)
		fmt.Fprintf(&b, "── %s\n%s", rel, diff.Unified(diff.Lines(string(orig[f]), string(cur)), 2))
	}
	return b.String()
}

func restore(orig map[string][]byte) {
	for f, b := range orig {
		nixedit.WriteFile(f, b)
	}
}

// Preview applies the changes to a temporary copy of the configuration and
// returns the combined diff. Fast: nothing is evaluated.
func (a *App) Preview(ctx context.Context, changes []Change) (string, error) {
	defer a.lockEdits()()
	tmp, err := os.MkdirTemp("", "gennix-preview-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	work := filepath.Join(tmp, "w")
	if _, err := workspace.Copy(a.Dir(), work, false); err != nil {
		return "", err
	}
	orig, summaries, notes, _, err := applyAll(ctx, a, filepath.Join(work, filepath.Base(a.editRoot())), work, changes)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, n := range notes {
		b.WriteString("  " + n + "\n")
	}
	if len(summaries) == 0 {
		b.WriteString("No change.\n")
		return b.String(), nil
	}
	for _, s := range summaries {
		b.WriteString("• " + s + "\n")
	}
	b.WriteString("\n" + diffFiles(orig, work))
	return b.String(), nil
}

// Apply writes the changes, verifies the complete system once, rolls
// everything back if NixOS rejects it, and records one new version.
func (a *App) Apply(ctx context.Context, changes []Change) (string, error) {
	return a.apply(ctx, changes, "", "")
}

// apply is Apply with a title for the version (before the summaries) and
// trailer lines after them (provenance).
func (a *App) apply(ctx context.Context, changes []Change, title, trailer string) (string, error) {
	if a.DryRun {
		s, err := a.Preview(ctx, changes)
		return s + "(dry run: nothing written)\n", err
	}
	if err := a.writable(); err != nil {
		return "", err
	}
	defer a.lockEdits()()

	orig, summaries, notes, touches, err := applyAll(ctx, a, a.editRoot(), a.Dir(), changes)
	if err != nil {
		restore(orig)
		return "", err
	}
	var b strings.Builder
	for _, n := range notes {
		b.WriteString("  " + n + "\n")
	}
	if len(summaries) == 0 {
		b.WriteString("No change.\n")
		return b.String(), nil
	}
	for _, s := range summaries {
		b.WriteString("• " + s + "\n")
	}
	b.WriteString("\n" + diffFiles(orig, a.Dir()))

	var paths [][]string
	for _, t := range touches {
		paths = append(paths, t.path)
	}
	// Force every option the configuration sets, not only the changed ones:
	// a bad value elsewhere would otherwise hide behind Nix's laziness.
	res, err := nixos.Check(ctx, a.Target(ctx), append(paths, a.userPaths()...))
	if err == nil {
		err = res.Err()
	}
	if err != nil {
		restore(orig)
		return "", fmt.Errorf("NixOS rejected this, so nothing was changed:\n%v", a.explainErr(ctx, err))
	}
	// A value can be written fine and still have no effect, because another
	// module overrides it (e.g. with mkForce). NixOS only reports the winner,
	// so check that the file we wrote is among the winners.
	for i, t := range touches {
		// (home settings are defined through home-manager.users.<user> in
		// configuration.nix, so their winning file is not home.nix)
		if t.unset || a.Home || i >= len(res.Paths) {
			continue
		}
		pi := res.Paths[i]
		for j, f := range pi.Files {
			pi.Files[j] = a.localize(f)
		}
		if pi.Found && !pi.Defines(t.file) {
			restore(orig)
			return "", fmt.Errorf("%s would have no effect, so nothing was changed: it is overridden by %s (priority %d, %s).\ngennix only writes changes that actually take effect",
				strings.Join(t.path, "."), strings.Join(pi.Files, ", "), pi.HighestPrio, prioName(pi.HighestPrio))
		}
	}
	drv, took := res.DrvPath, res.Took
	msg := summaries[0]
	if len(summaries) > 1 {
		msg = fmt.Sprintf("%d changes: %s", len(summaries), strings.Join(summaries, "; "))
	}
	if title != "" {
		msg = title + ": " + msg
	}
	if trailer != "" {
		msg += "\n\n" + strings.TrimRight(trailer, "\n")
	}
	// every change that is kept is a version: one that cannot be recorded is
	// put back, so the files never differ from their history unnoticed
	if err := workspace.Commit(a.Dir(), msg); err != nil {
		restore(orig)
		return "", fmt.Errorf("%v, so nothing was changed", err)
	}
	fmt.Fprintf(&b, "✓ verified in %.1fs (%s)\n  Try it: gennix vm   ·   deploy: gennix apply\n", took.Seconds(), filepath.Base(drv))
	for _, w := range res.Warnings {
		fmt.Fprintf(&b, "! NixOS warning: %s\n", w)
	}
	b.WriteString(a.secretWarnings(ctx, changes))
	return b.String(), nil
}

// secretWarnings warns, after a change, about each secret it wrote as text.
func (a *App) secretWarnings(ctx context.Context, changes []Change) string {
	ox, err := a.layerOptions(ctx)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, c := range changes {
		if c.Unset || c.Value == nil || c.Option == "" {
			continue
		}
		if o, ok := ox.Lookup(c.Option); ok {
			if w := ox.SecretWarning(o); w != "" {
				fmt.Fprintf(&b, "! %s: %s\n", c.Option, w)
			}
		}
	}
	return b.String()
}

func (a *App) writable() error {
	if a.SystemConfig == "" {
		return errNoConfig
	}
	if os.Geteuid() == 0 {
		return fmt.Errorf("gennix does not change configurations as root: run it as yourself (it asks for sudo when deploying)")
	}
	if a.ConfigName == "system" {
		// the running system's own configuration (/etc/nixos) is never
		// changed, whatever its permissions: work on a copy
		return fmt.Errorf("configuration system (%s) is the running system's own and is never changed; make your own copy with: gennix new <name>", a.SystemConfig)
	}
	if real, err := filepath.EvalSymlinks(a.editRoot()); err == nil {
		if err := nixedit.Writable(real); err != nil {
			return err
		}
	}
	if err := (nixos.Target{Untrusted: a.Untrusted}).Allowed(); err != nil {
		return err
	}
	if a.Home && !a.HasHome() {
		return fmt.Errorf("Home Manager is not set up for configuration %s; set it up with: gennix home init", a.ConfigName)
	}
	f, err := os.OpenFile(a.editRoot(), os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("configuration %s (%s) cannot be changed here; create your own with: gennix new <name>", a.ConfigName, a.SystemConfig)
	}
	f.Close()
	// every change starts from a saved version, so a version holds exactly
	// one change and undo never takes your own edits with it
	return workspace.Clean(a.Dir())
}

// mainRel is the main file relative to the configuration directory.
func (a *App) mainRel() string {
	rel, err := filepath.Rel(a.Dir(), a.SystemConfig)
	if err != nil {
		return filepath.Base(a.SystemConfig)
	}
	return rel
}

// Save records your own edits to the configuration's files as a version,
// after checking that the configuration still works.
func (a *App) Save(ctx context.Context, msg string) (string, error) {
	if a.SystemConfig == "" {
		return "", errNoConfig
	}
	defer a.lockEdits()()
	dirty, err := workspace.Dirty(a.Dir())
	if err != nil {
		return "", err
	}
	if len(dirty) == 0 {
		return "Nothing to save: every file matches the latest version.\n", nil
	}
	res, err := nixos.Check(ctx, a.Target(ctx), a.userPaths())
	if err == nil {
		err = res.Err()
	}
	if err != nil {
		return "", fmt.Errorf("not saved: with these edits the configuration does not work:\n%v\nFix them, or throw them away with: gennix discard", a.explainErr(ctx, err))
	}
	if msg == "" {
		msg = "Own edits: " + strings.Join(dirty, ", ")
	}
	secrets, err := workspace.Save(a.Dir(), msg)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "✓ verified and saved as version %s: %s\n", workspace.Head(a.Dir()), strings.Join(dirty, ", "))
	b.WriteString(SecretsNote(secrets))
	b.WriteString(PlainSecretsNote(a.SystemConfig, a.Dir()))
	return b.String(), nil
}

// Discard throws away unsaved edits (files get their saved content back).
func (a *App) Discard() (string, error) {
	if a.SystemConfig == "" {
		return "", errNoConfig
	}
	defer a.lockEdits()()
	restored, untracked, err := workspace.Discard(a.Dir())
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if len(restored) == 0 {
		b.WriteString("No unsaved changes to saved files.\n")
	} else {
		fmt.Fprintf(&b, "✓ back to the saved version: %s\n", strings.Join(restored, ", "))
	}
	if len(untracked) > 0 {
		fmt.Fprintf(&b, "New files were left alone (delete them yourself if you do not want them, or save them): %s\n", strings.Join(untracked, ", "))
	}
	return b.String(), nil
}

// SecretsNote explains secret-looking files that were kept out of the history.
func SecretsNote(secrets []string) string {
	if len(secrets) == 0 {
		return ""
	}
	return fmt.Sprintf("! These look like secrets (private keys, passwords): %s\n"+
		"  They stay in the folder but are NOT saved in the version history (or on GitHub).\n"+
		"  Note: a secret the configuration refers to as a path is copied into the world-readable\n"+
		"  Nix store when you deploy; keep secrets outside the configuration (e.g. /run/keys or sops-nix).\n",
		strings.Join(secrets, ", "))
}

// Convenience wrappers for a single change.
func (a *App) SetOption(ctx context.Context, name string, v any) (string, error) {
	return a.Apply(ctx, []Change{{Option: name, Value: v}})
}

func (a *App) UnsetOption(ctx context.Context, name string) (string, error) {
	return a.Apply(ctx, []Change{{Option: name, Unset: true}})
}

func (a *App) EditPackages(ctx context.Context, add, remove []string) (string, error) {
	var b strings.Builder
	if ix, err := a.Index(ctx); err == nil {
		for _, n := range add {
			if slices.Contains(a.Installed(), n) {
				continue // reported as "already installed" below
			}
			if p, ok := ix.Lookup(n); ok {
				fmt.Fprintf(&b, "+ %s %s — %s\n", p.Attr, p.Version, p.Desc)
			}
		}
	}
	s, err := a.Apply(ctx, []Change{{AddPkgs: add, RmPkgs: remove}})
	return b.String() + s, err
}

// --- versions -------------------------------------------------------------------

func (a *App) History(n int) (string, error) {
	if a.SystemConfig == "" {
		return "", errNoConfig
	}
	vs, err := workspace.History(a.Dir(), n)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, v := range vs {
		fmt.Fprintf(&b, "%s  %s  %s\n", v.ID, v.When.Format("2006-01-02 15:04"), workspace.Subject(v.Message))
	}
	b.WriteString("\nDetails: gennix show <version>   ·   go back: gennix restore <version>\n")
	return b.String(), nil
}

func (a *App) ShowVersion(id string) (string, error) {
	if a.SystemConfig == "" {
		return "", errNoConfig
	}
	return workspace.ShowVersion(a.Dir(), id)
}

func (a *App) verifyAfter(ctx context.Context, what string) string {
	if _, _, err := nixos.Verify(ctx, a.Target(ctx)); err != nil {
		return what + "\nWARNING: the configuration does not evaluate now:\n" + a.explainErr(ctx, err).Error() + "\n"
	}
	return what + "\n✓ verified\n"
}

func (a *App) Undo(ctx context.Context) (string, error) {
	if a.Agent {
		return "", errAgentVersions
	}
	if err := a.writable(); err != nil {
		return "", err
	}
	defer a.lockEdits()()
	what, err := workspace.Undo(a.Dir(), a.mainRel())
	if err != nil {
		return "", err
	}
	return a.verifyAfter(ctx, "Undone: "+what), nil
}

func (a *App) Restore(ctx context.Context, id string) (string, error) {
	if a.Agent {
		return "", errAgentVersions
	}
	if err := a.writable(); err != nil {
		return "", err
	}
	defer a.lockEdits()()
	what, err := workspace.Restore(a.Dir(), id, a.mainRel())
	if err != nil {
		return "", err
	}
	return a.verifyAfter(ctx, fmt.Sprintf("Restored to version %s (%s)", id, what)), nil
}

// --- reading --------------------------------------------------------------------

func Describe(p pkgindex.Pkg, installed bool) string {
	mark := "[ ]"
	if installed {
		mark = "[x]"
	}
	desc := p.Desc
	if desc == "" {
		desc = "(no description)"
	}
	star := ""
	if pkgindex.IsFavorite(p.Attr) {
		star = "★ "
	}
	return fmt.Sprintf("%s %s%s %s — %s", mark, star, p.Attr, p.Version, desc)
}

// Installed returns the packages in environment.systemPackages.
func (a *App) Installed() []string {
	if a.SystemConfig == "" {
		return nil
	}
	if a.Home {
		pk, _ := nixedit.PackagesAt(a.homeFile(), nixedit.HomePackages)
		return pk
	}
	pk, _ := nixedit.Packages(a.SystemConfig)
	return pk
}

func (a *App) ListPackages(ctx context.Context) (string, error) {
	if a.SystemConfig == "" {
		return "", errNoConfig
	}
	pkgs, err := nixedit.Packages(a.SystemConfig)
	if a.Home {
		pkgs, err = nixedit.PackagesAt(a.homeFile(), nixedit.HomePackages)
	}
	if err != nil {
		return "", err
	}
	ix, _ := a.Index(ctx)
	if len(pkgs) == 0 && len(a.InstalledByModule(ctx)) == 0 {
		return "No packages in environment.systemPackages.\n", nil
	}
	var b strings.Builder
	for _, n := range pkgs {
		p := pkgindex.Pkg{Attr: n}
		if ix != nil {
			p, _ = ix.Lookup(n)
		}
		b.WriteString(Describe(p, true) + "\n")
	}
	if by := a.InstalledByModule(ctx); len(by) > 0 {
		b.WriteString("\nAlso installed, by a NixOS module that is on (turn the module off to remove it):\n")
		for _, n := range slices.Sorted(maps.Keys(by)) {
			p := pkgindex.Pkg{Attr: n}
			if ix != nil {
				p, _ = ix.Lookup(n)
			}
			b.WriteString(Describe(p, true) + "  (by " + by[n] + ")\n")
		}
	}
	return b.String(), nil
}

func (a *App) SearchPackages(ctx context.Context, query string, limit int) (string, error) {
	ix, err := a.Index(ctx)
	if err != nil {
		return "", err
	}
	inst := a.Installed()
	for p := range a.InstalledByModule(ctx) {
		inst = append(inst, p)
	}
	hits := ix.Search(query, limit)
	if len(hits) == 0 {
		return fmt.Sprintf("Nothing found for %q in %s.\n", query, a.Channel), nil
	}
	var b strings.Builder
	for _, p := range hits {
		b.WriteString(Describe(p, slices.Contains(inst, p.Attr)) + "\n")
	}
	fmt.Fprintf(&b, "\n(%s, catalogue is %s old)\n", a.Channel, ix.Age())
	return b.String(), nil
}

func (a *App) PackageInfo(ctx context.Context, attr string) (string, error) {
	ix, err := a.Index(ctx)
	if err != nil {
		return "", err
	}
	p, ok := ix.Lookup(attr)
	if !ok {
		return "", fmt.Errorf("%s is not in the package catalogue (%s); try pkg search", attr, a.Channel)
	}
	state := "no"
	if slices.Contains(a.Installed(), attr) {
		state = "yes"
	} else if by, ok := a.InstalledByModule(ctx)[attr]; ok {
		state = "yes, by " + by + " (turn that off to remove it)"
	}
	return fmt.Sprintf("Package:      %s\nVersion:      %s\nDescription:  %s\nHomepage:     %s\nInstalled:    %s\n",
		p.Attr, p.Version, p.Desc, p.Homepage, state), nil
}

// ConfigValues returns what your config files set, per option path.
func (a *App) ConfigValues() map[string]nixsrc.Binding {
	out := map[string]nixsrc.Binding{}
	if a.SystemConfig == "" {
		return out
	}
	files, err := nixsrc.Tree(a.editRoot())
	if err != nil {
		return out
	}
	for _, f := range files {
		for _, b := range f.Bindings {
			out[b.Path] = b
		}
	}
	return out
}

func oneLine(s string, n int) string {
	s = strings.SplitN(s, "\n", 2)[0]
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (a *App) SearchOptions(ctx context.Context, query string, limit int) (string, error) {
	ox, err := a.layerOptions(ctx)
	if err != nil {
		return "", err
	}
	hits := ox.Search(query, limit)
	if len(hits) == 0 {
		return fmt.Sprintf("No options found for %q.\nNot everything is a NixOS option: how your desktop looks and behaves (dark mode, wallpaper,\nshortcuts) is set in its own settings app, or system-wide with programs.dconf.profiles.\nLooking for a program? Try: gennix pkg search %s\n", query, query), nil
	}
	cur := a.ConfigValues()
	var b strings.Builder
	for _, o := range hits {
		state := ""
		if bd, ok := cur[o.Name]; ok {
			state = "  [in your config: " + strings.Join(strings.Fields(bd.Value), " ") + "]"
		}
		fmt.Fprintf(&b, "%s  (%s)%s\n    %s\n", o.Name, o.Type, state, oneLine(o.Desc, 110))
	}
	fmt.Fprintf(&b, "\n(%d options in %s, catalogue is %s old · details: gennix option info <name>)\n", len(ox.Opts), a.Channel, ox.Age())
	return b.String(), nil
}

// OptionInfo: docs from the catalogue (fast, no evaluation) plus what your
// config sets. For the real final value use Explain.
func (a *App) OptionInfo(ctx context.Context, name string) (string, error) {
	ox, err := a.layerOptions(ctx)
	if err != nil {
		return "", err
	}
	o, ok := ox.Lookup(name)
	if !ok {
		return "", fmt.Errorf("%q is not a known %s option; search with: gennix option search <words>", name, a.layerName())
	}
	var b strings.Builder
	ex := o.Explain()
	fmt.Fprintf(&b, "%s\n\nIn plain words:\n%s\n", name, indentWrap(ex.Text, 78))
	if ex.Example != "" {
		fmt.Fprintf(&b, "  Example: %s\n", strings.Trim(ex.Example, "`"))
	}
	if len(ex.Related) > 0 {
		fmt.Fprintf(&b, "  See also: %s\n", strings.Join(ex.Related, ", "))
	}
	if bl, ok := optindex.BlockOf(name); ok {
		fmt.Fprintf(&b, "\n! %s\n", strings.TrimSpace(indentWrap(bl.Explain(), 78)))
	} else if w := ox.SecretWarning(o); w != "" {
		fmt.Fprintf(&b, "\n! %s\n", strings.TrimSpace(indentWrap(w, 78)))
	}
	fmt.Fprintf(&b, "\nNixOS says:\n  %s\n\nType:      %s — %s\nCategory:  %s\n", strings.ReplaceAll(o.Desc, "\n", "\n  "), o.Type, optindex.PlainType(o.Type), optindex.CategoryOf(o))
	if o.Default != "" {
		fmt.Fprintf(&b, "Default:   %s\n", o.Default)
	}
	if bd, ok := a.ConfigValues()[name]; ok {
		fmt.Fprintf(&b, "In your config: %s  (%s, line %d)\n", strings.Join(strings.Fields(bd.Value), " "), bd.Kind, bd.Line)
	} else {
		b.WriteString("In your config: not set (the default applies)\n")
	}
	if set, ok := a.Choices(ctx, o); ok {
		k := "choose from"
		if !set.Domain.Exhaustive {
			k = "suggestions in"
		}
		fmt.Fprintf(&b, "Values:    %s a list (%d): gennix option choices %s\n", k, len(set.Choices), name)
	}
	fmt.Fprintf(&b, "\nChange it:  gennix set %s <value>\n", name)
	return b.String(), nil
}

// Categories lists the option categories, the groups of one category, or the
// options of one group.
func (a *App) Categories(ctx context.Context, args []string) (string, error) {
	ox, err := a.layerOptions(ctx)
	if err != nil {
		return "", err
	}
	cur := a.ConfigValues()
	setIn := func(opts []optindex.Option) int {
		n := 0
		for _, o := range opts {
			if _, ok := cur[o.Name]; ok {
				n++
			}
		}
		return n
	}
	var b strings.Builder
	if len(args) == 0 {
		for i, c := range ox.Categories() {
			n := 0
			for _, g := range c.Groups {
				n += setIn(g.Opts)
			}
			set := ""
			if n > 0 {
				set = fmt.Sprintf(", %d set in your config", n)
			}
			fmt.Fprintf(&b, "%2d. %-29s %s\n    %d options in %d groups%s\n", i+1, c.Name, c.Desc, c.Count, len(c.Groups), set)
		}
		b.WriteString("\nOpen one: gennix option list <number or name>\n")
		return b.String(), nil
	}
	cat := ox.FindCategory(args[0])
	if cat == nil {
		return "", fmt.Errorf("no category %q; see: gennix option list", args[0])
	}
	if len(args) == 1 {
		fmt.Fprintf(&b, "%s — %s\n\n", cat.Name, cat.Desc)
		for i, g := range cat.Groups {
			set := ""
			if n := setIn(g.Opts); n > 0 {
				set = fmt.Sprintf(" (%d set)", n)
			}
			fmt.Fprintf(&b, "%4d. %-40s %3d options%s  %s\n", i+1, g.Key, len(g.Opts), set, oneLine(g.Title, 70))
		}
		fmt.Fprintf(&b, "\nOpen a group: gennix option list %q <number or name>\n", args[0])
		return b.String(), nil
	}
	g := cat.FindGroup(args[1])
	if g == nil {
		return "", fmt.Errorf("no group %q in %s", args[1], cat.Name)
	}
	fmt.Fprintf(&b, "%s › %s\n\n", cat.Name, g.Key)
	for _, o := range g.Opts {
		val := "default: " + oneLine(o.Default, 40)
		if bd, ok := cur[o.Name]; ok {
			val = "SET: " + strings.Join(strings.Fields(bd.Value), " ")
		}
		fmt.Fprintf(&b, "%s  (%s)\n    %s\n    %s\n", o.Name, oneLine(o.Type, 60), oneLine(o.Desc, 110), val)
	}
	return b.String(), nil
}

// --- the existing system configuration (read-only) ----------------------------

func isUserFile(p string) bool { return !strings.HasPrefix(p, "/nix/store/") }

// Overview summarizes the system configuration per file, in plain language.
func (a *App) Overview() (string, error) {
	if a.SystemConfig == "" {
		return "", errNoConfig
	}
	files, err := nixsrc.Tree(a.SystemConfig)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	var nLit, nPkg, nCode int
	for _, f := range files {
		fmt.Fprintf(&b, "%s\n", f.Path)
		if f.HasError {
			b.WriteString("  ! this file contains syntax errors\n")
		}
		for _, bd := range f.Bindings {
			val := bd.Value
			switch bd.Kind {
			case nixsrc.Literal:
				nLit++
			case nixsrc.PackageList:
				nPkg++
				val = strings.Join(bd.Items, " ")
			case nixsrc.Code:
				nCode++
			}
			val = strings.Join(strings.Fields(val), " ")
			if r := []rune(val); len(r) > 50 {
				val = string(r[:49]) + "…"
			}
			fmt.Fprintf(&b, "  l%-4d %-44s %-50s %s\n", bd.Line, bd.Path, val, bd.Detail)
		}
		for _, imp := range f.Imports {
			fmt.Fprintf(&b, "  → imports %s\n", imp)
		}
		for _, ext := range f.External {
			fmt.Fprintf(&b, "  → imports (external) %s\n", ext)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%d files · %d fixed values and %d package lists (gennix can edit these) · %d pieces of code (read-only)\n",
		len(files), nLit, nPkg, nCode)
	return b.String(), nil
}

// Explain explains one option: what it is, its real value, and where it is set.
func (a *App) Explain(ctx context.Context, option string) (string, error) {
	if a.SystemConfig == "" {
		return "", errNoConfig
	}
	o, err := nixos.Explain(ctx, a.Target(ctx), option)
	if err != nil {
		return "", a.explainErr(ctx, err)
	}
	if !o.Found {
		return "", fmt.Errorf("%q is not a NixOS option (tip: gennix option search)", option)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", o.Option)
	if ox, err := a.layerOptions(ctx); err == nil {
		if co, ok := ox.Lookup(o.Option); ok {
			if ex := co.Explain(); ex.Written {
				fmt.Fprintf(&b, "In plain words:\n%s\n\n", indentWrap(ex.Text, 78))
			}
		}
	}
	if o.Description != "" {
		fmt.Fprintf(&b, "NixOS says:\n  %s\n\n", strings.ReplaceAll(o.Description, "\n", "\n  "))
	}
	fmt.Fprintf(&b, "Type:     %s\n", o.Type)
	if option != o.Option {
		fmt.Fprintf(&b, "Value (%s): %s\n", strings.TrimPrefix(option, o.Option+"."), o.Value)
	} else {
		fmt.Fprintf(&b, "Value:    %s\n", o.Value)
	}
	if o.Default != nil {
		fmt.Fprintf(&b, "Default:  %s\n", *o.Default)
	}

	var user, system []string
	for _, f := range o.Files {
		f = a.localize(f)
		if isUserFile(f) {
			user = append(user, f)
		} else {
			system = append(system, f)
		}
	}
	b.WriteString("\nWhere it comes from:\n")
	if len(user)+len(system) == 0 {
		b.WriteString("  Not set anywhere: the NixOS default applies.\n")
	}
	for _, f := range user {
		pf, err := nixsrc.Parse(f)
		if err != nil {
			fmt.Fprintf(&b, "  %s (unreadable: %v)\n", f, err)
			continue
		}
		hits := pf.Find(option)
		if len(hits) == 0 {
			fmt.Fprintf(&b, "  %s (through code gennix cannot point at)\n", f)
		}
		for _, h := range hits {
			verdict := "fixed value: gennix can change this"
			switch h.Kind {
			case nixsrc.PackageList:
				verdict = "package list: gennix can install/remove packages"
			case nixsrc.Code:
				verdict = "computed (" + h.Detail + "): read-only"
			}
			val := strings.Join(strings.Fields(h.Value), " ")
			if r := []rune(val); len(r) > 60 {
				val = string(r[:59]) + "…"
			}
			fmt.Fprintf(&b, "  %s:%d  %s = %s\n    → %s\n", f, h.Line, h.Path, val, verdict)
		}
	}
	seen := map[string]bool{}
	for _, f := range system {
		if !seen[f] {
			seen[f] = true
			fmt.Fprintf(&b, "  NixOS module %s\n", nixosModuleName(f))
		}
	}
	if w, err := a.WhoWins(ctx, []string{option}); err == nil {
		if p, ok := w[option]; ok && p.Found {
			_, yours := a.ConfigValues()[option]
			fmt.Fprintf(&b, "\nWho wins:\n  %s\n", strings.ReplaceAll(a.DescribeWinner(p, yours), "\n", "\n  "))
		}
	}
	return b.String(), nil
}

func nixosModuleName(storePath string) string {
	if i := strings.Index(storePath, "/nixos/modules/"); i >= 0 {
		return storePath[i+len("/nixos/modules/"):]
	}
	return storePath
}

// Verify checks the complete system configuration: syntax of every file plus
// a full evaluation. ok=false when something is wrong.
func (a *App) Verify(ctx context.Context) (report string, ok bool, err error) {
	if a.SystemConfig == "" {
		return "", false, errNoConfig
	}
	var b strings.Builder
	ok = true
	files, err := nixsrc.Tree(a.SystemConfig)
	if err != nil {
		return "", false, err
	}
	b.WriteString("1. Syntax (tree-sitter)\n")
	for _, f := range files {
		state := "ok"
		if f.HasError {
			state, ok = "SYNTAX ERROR", false
		} else if len(f.Bindings) == 0 && len(f.Imports) == 0 && len(f.External) > 0 {
			state = "unreadable"
		}
		fmt.Fprintf(&b, "   %-12s %s\n", state, f.Path)
	}
	b.WriteString("\n2. Full system evaluation, every value you set forced (nothing is built)\n")
	res, err := nixos.Check(ctx, a.Target(ctx), a.userPaths())
	if err == nil {
		err = res.Err()
	}
	var drv string
	var took time.Duration
	if res != nil {
		drv, took = res.DrvPath, res.Took
	}
	if err != nil {
		ok = false
		fmt.Fprintf(&b, "   FAILED after %.1fs:\n   %s\n", took.Seconds(), strings.ReplaceAll(a.explainErr(ctx, err).Error(), "\n", "\n   "))
	} else {
		fmt.Fprintf(&b, "   ok in %.1fs → %s\n", took.Seconds(), drv)
		if why := res.RestartAfter(); why != "" {
			fmt.Fprintf(&b, "   ↻ brings %s: it starts at the next restart (nothing forces one)\n", why)
		}
		for _, w := range res.Warnings {
			fmt.Fprintf(&b, "   ! warning: %s\n", w)
		}
	}
	// deprecated names still in the configuration
	var notes []string
	seen := map[string]bool{}
	for _, f := range files {
		for _, bd := range f.Bindings {
			if d, found := a.deprecated(ctx, bd.Path); found && !seen[d.Path] && d.Kind != "hidden" {
				seen[d.Path] = true
				notes = append(notes, fmt.Sprintf("   ! %s:%d  %s", a.shortFile(f.Path), bd.Line, d.Explain()))
			}
		}
	}
	if len(notes) > 0 {
		b.WriteString("\n3. Outdated option names\n" + strings.Join(notes, "\n") + "\n")
	}
	if ok {
		b.WriteString("\nResult: the configuration is valid.\n")
	} else {
		b.WriteString("\nResult: something is wrong, see above.\n")
	}
	return b.String(), ok, nil
}

func prioName(p int) string {
	switch {
	case p <= 10:
		return "VM override"
	case p <= 50:
		return "forced with mkForce"
	case p < 100:
		return "override"
	case p == 100:
		return "a plain value"
	case p <= 1000:
		return "a default (mkDefault)"
	}
	return "the option default"
}

// userPaths returns every option path set in the configuration's own files.
func (a *App) userPaths() [][]string {
	files, err := nixsrc.Tree(a.SystemConfig)
	if err != nil {
		return nil
	}
	var out [][]string
	for _, f := range files {
		for _, b := range f.Bindings {
			// Only fixed values and package lists: forcing computed values or
			// lists of records whole would also force sub-options that are
			// legitimately left unset (e.g. swapDevices.*.label).
			if b.Kind == nixsrc.Literal || b.Kind == nixsrc.PackageList {
				out = append(out, b.Segs)
			}
		}
	}
	if a.HasHome() {
		if hf, err := nixsrc.Parse(a.homeFile()); err == nil {
			prefix := []string{"home-manager", "users", a.homeUser()}
			for _, b := range hf.Bindings {
				if b.Kind == nixsrc.Literal || b.Kind == nixsrc.PackageList {
					out = append(out, append(append([]string(nil), prefix...), b.Segs...))
				}
			}
		}
	}
	return out
}

// userFiles returns the configuration's own files.
func (a *App) userFiles() []string {
	files, err := nixsrc.Tree(a.SystemConfig)
	if err != nil {
		return nil
	}
	// path endings (/<config>/file.nix), so they also match the store copy
	// Nix evaluates for flakes
	out := make([]string, len(files))
	base := filepath.Base(a.Dir())
	for i, f := range files {
		rel, err := filepath.Rel(a.Dir(), f.Path)
		if err != nil || strings.HasPrefix(rel, "..") {
			out[i] = f.Path
			continue
		}
		out[i] = "/" + base + "/" + rel
	}
	return out
}

// WhoWins evaluates once which definitions win for each option: the effective
// value, the winning files and their priority, and whether your files win.
func (a *App) WhoWins(ctx context.Context, names []string) (map[string]nixos.Probe, error) {
	if a.SystemConfig == "" {
		return nil, errNoConfig
	}
	paths := make([][]string, len(names))
	for i, n := range names {
		paths[i] = nixsrc.SplitPath(n)
	}
	r, err := nixos.ProbeOptions(ctx, a.Target(ctx), paths, a.userFiles())
	if err != nil {
		return nil, err
	}
	out := make(map[string]nixos.Probe, len(names))
	for i, p := range r.Options {
		if i < len(names) {
			out[names[i]] = p
		}
	}
	return out, nil
}

// DescribeWinner explains in plain words who determines an option's value.
func (a *App) DescribeWinner(p nixos.Probe, yours bool) string {
	if !p.Found {
		return ""
	}
	val := "(none)"
	if p.Value != nil {
		val = *p.Value
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Effective: %s", val)
	switch {
	case p.HighestPrio >= 1500:
		b.WriteString("  (NixOS default)")
	case len(p.Winners) > 0:
		var files []string
		for _, w := range p.Winners {
			files = append(files, a.shortFile(w.File))
		}
		fmt.Fprintf(&b, "  (%s, from %s)", nixos.PrioName(p.HighestPrio), strings.Join(files, ", "))
	}
	if yours && !p.UserWins {
		b.WriteString("\nYour value is OVERRIDDEN and has no effect.")
	}
	return b.String()
}

func (a *App) shortFile(f string) string {
	f = a.localize(f)
	if rel, err := filepath.Rel(a.Dir(), f); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	if i := strings.Index(f, "/nixos/modules/"); i >= 0 {
		return "NixOS module " + f[i+len("/nixos/modules/"):]
	}
	return f
}

// hints connects error explanations to the catalogues ("did you mean …").
func (a *App) hints(ctx context.Context) nixerr.Hints {
	return nixerr.Hints{
		SuggestOption: func(name string) []string {
			ox, err := a.layerOptions(ctx)
			if err != nil {
				return nil
			}
			segs := nixsrc.SplitPath(name)
			best := map[string]int{}
			for _, o := range ox.Opts {
				os := nixsrc.SplitPath(o.Name)
				if len(os) < len(segs) || os[0] != segs[0] {
					continue
				}
				cand := strings.Join(os[:len(segs)], ".")
				if d := nixerr.Distance(cand, name); d > 0 && d <= 3 {
					best[cand] = d
				}
			}
			return closest(best, 2)
		},
		SuggestPackage: func(name string) []string {
			ix, err := a.Index(ctx)
			if err != nil {
				return nil
			}
			stem := strings.TrimRight(name, "0123456789_-.")
			best := map[string]int{}
			for _, p := range ix.Pkgs {
				if strings.Contains(p.Attr, ".") {
					continue
				}
				if d := nixerr.Distance(p.Attr, name); d <= 2 {
					best[p.Attr] = d
				} else if len(stem) >= 4 && strings.HasPrefix(p.Attr, stem) && len(p.Attr) <= len(name)+2 {
					best[p.Attr] = 3
				}
			}
			return closest(best, 3)
		},
		Deprecated: func(name string) (string, bool) {
			if d, ok := a.deprecated(ctx, name); ok {
				return d.Explain(), true
			}
			return "", false
		},
	}
}

func closest(m map[string]int, n int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if m[out[i]] != m[out[j]] {
			return m[out[i]] < m[out[j]]
		}
		return out[i] < out[j]
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// LastErrorLog is where the full output of the last Nix error is kept.
func LastErrorLog() string {
	dir, _ := os.UserCacheDir()
	return filepath.Join(dir, "gennix", "last-error.log")
}

// Diagnose explains Nix output in plain language and keeps the full output in
// LastErrorLog for whoever wants the details.
func (a *App) Diagnose(ctx context.Context, raw string) string {
	os.MkdirAll(filepath.Dir(LastErrorLog()), 0o755)
	os.WriteFile(LastErrorLog(), []byte(raw), 0o644)
	return nixerr.Explain(raw, a.Dir(), a.hints(ctx)).String() + "  (full Nix output: " + LastErrorLog() + ")\n"
}

// explainErr turns a failed evaluation into a diagnosis; other errors pass through.
func (a *App) explainErr(ctx context.Context, err error) error {
	var ne *nixos.Error
	if errors.As(err, &ne) {
		return fmt.Errorf("%s", strings.TrimRight(a.Diagnose(ctx, ne.Raw), "\n"))
	}
	return err
}

// Target says how to evaluate the configuration: through the channel
// (NIX_PATH), or through its flake when the directory has a flake.nix.
func (a *App) Target(ctx context.Context) nixos.Target {
	t := nixos.Target{Kind: "channel", Config: a.SystemConfig, Nixpkgs: a.Nixpkgs}
	if a.Remote != "" && a.RemoteNixpkgs != "" {
		t.Nixpkgs = a.RemoteNixpkgs
	}
	if a.SystemConfig == "" {
		return t
	}
	t.Untrusted = a.Untrusted
	if _, err := os.Stat(filepath.Join(a.Dir(), "flake.nix")); err != nil {
		return t
	}
	t.Kind, t.Flake, t.Host = "flake", workspace.FlakeRef(a.Dir()), a.Host
	if t.Untrusted != "" {
		return t // not even its machine list is evaluated
	}
	if t.Host == "" {
		a.cacheMu.Lock()
		h, known := a.hostFor[t.Flake]
		a.cacheMu.Unlock()
		if known {
			t.Host = h
		}
	}
	if t.Host == "" {
		// like nixos-rebuild: the machine named like this one; a flake with
		// a single machine is that machine. Otherwise gennix does not guess
		// (it would build another machine's system); Allowed explains.
		if hosts, err := nixos.FlakeHosts(ctx, t.Flake); err == nil && len(hosts) > 0 {
			// deployed to another machine: this computer's name says nothing
			me := ""
			if a.Remote == "" {
				me, _ = os.Hostname()
			}
			for _, h := range hosts {
				if h == me && me != "" {
					t.Host = h
				}
			}
			if t.Host == "" && len(hosts) == 1 {
				t.Host = hosts[0]
			}
			if t.Host == "" {
				t.Machines = hosts
			} else {
				// remembered, not written to a.Host: a getter must not change
				// the App (and it runs from background work)
				a.cacheMu.Lock()
				if a.hostFor == nil {
					a.hostFor = map[string]string{}
				}
				a.hostFor[t.Flake] = t.Host
				a.cacheMu.Unlock()
			}
		}
	}
	return t
}

// adminGroups names a group in an extraGroups value that amounts to root
// (wheel, or control over containers/VMs that can mount the host).
var rootGroups = map[string]bool{"wheel": true, "docker": true, "lxd": true, "incus-admin": true, "libvirtd": true, "podman": true, "root": true, "sudo": true, "adm": true,
	"disk": true, "shadow": true, "kmem": true} // disk: raw block devices; shadow: password hashes; kmem: kernel memory

// adminGroups: the group giving root rights that a change adds a user to, if
// any: through a user's extraGroups or primary group, or through a group's
// members (users.groups.wheel.members).
func adminGroups(c Change) string {
	segs := nixsrc.SplitPath(c.Option)
	switch {
	case strings.HasSuffix(c.Option, ".extraGroups"):
		list, _ := c.Value.([]any)
		for _, v := range list {
			if s, _ := v.(string); rootGroups[s] {
				return s
			}
		}
	case len(segs) == 4 && segs[0] == "users" && segs[1] == "users" && segs[3] == "group":
		if s, _ := c.Value.(string); rootGroups[s] {
			return s
		}
	case len(segs) == 4 && segs[0] == "users" && segs[1] == "groups" && segs[3] == "members" && rootGroups[segs[2]]:
		return segs[2]
	}
	return ""
}

// indentWrap wraps text at width, indented by two spaces.
func indentWrap(text string, width int) string {
	var b strings.Builder
	line := " "
	for _, w := range strings.Fields(text) {
		if len(line)+1+len(w) > width && line != " " {
			b.WriteString(line + "\n")
			line = " "
		}
		line += " " + w
	}
	b.WriteString(line)
	return b.String()
}

// advancedHow says how an Advanced change can be made: by the user with
// --advanced, never by an agent.
func (a *App) advancedHow() string {
	if a.Agent {
		return "An agent cannot make Advanced changes. Tell the user what you would change and why; they can make it themselves with `gennix set <option> <value> --advanced`, or in the TUI after pressing a (Advanced), and try it with `gennix vm` before deploying"
	}
	return "Change it with --advanced (and try the result with gennix vm before deploying)"
}

// InstalledByModule: packages that a program module installs because it is
// on in the configuration (programs.firefox.enable installs firefox), by
// package, with the option that does it. Not for Home Manager.
func (a *App) InstalledByModule(ctx context.Context) map[string]string {
	if a.SystemConfig == "" || a.Home {
		return nil
	}
	ox, err := a.Options(ctx)
	if err != nil {
		return nil
	}
	ix, err := a.Index(ctx)
	if err != nil {
		return nil
	}
	vals := a.ConfigValues()
	value := func(o string) string { return vals[o].Value }
	return apps.Build(ox, ix).ModuleInstalled(slices.Collect(maps.Keys(vals)), value)
}

// PlainSecretsNote warns about secrets written as text in the configuration's
// Nix files (a Wi-Fi psk, a token, a private key): they are in the version
// history, would go along to GitHub, and are copied into the world-readable
// Nix store. Empty when there are none.
func PlainSecretsNote(main, dir string) string {
	files, err := nixsrc.Tree(main)
	if err != nil {
		return ""
	}
	var found []string
	for _, f := range files {
		rel, err := filepath.Rel(dir, f.Path)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		for _, b := range f.Bindings {
			if b.Kind != nixsrc.Literal || !optindex.SecretName(b.Path) {
				continue
			}
			if s, ok := nixexpr.Unquote(b.Value); ok && s != "" {
				found = append(found, fmt.Sprintf("%s:%d %s", rel, b.Line, b.Path))
			}
		}
	}
	if len(found) == 0 {
		return ""
	}
	return fmt.Sprintf("! Secrets written as text in the configuration: %s\n"+
		"  They are in the version history (and on GitHub if you ever push it) and in the world-readable\n"+
		"  Nix store. Move each to a file outside the configuration, readable by root only, and use the\n"+
		"  option's File variant instead (pskFile, passwordFile, tokenFile, …). Then change the secret:\n"+
		"  the old one stays in the history.\n", strings.Join(found, ", "))
}

// LastVersion describes the latest version of the configuration (what undo
// would take back): "10 Dec 10:56 · 8 changes: …". Empty when unknown.
func (a *App) LastVersion() string {
	if a.SystemConfig == "" {
		return ""
	}
	vs, err := workspace.History(a.Dir(), 1)
	if err != nil || len(vs) == 0 {
		return ""
	}
	msg := workspace.Subject(vs[0].Message)
	if r := []rune(msg); len(r) > 90 {
		msg = string(r[:90]) + "…"
	}
	return vs[0].When.Format("2 Jan 15:04") + " · " + msg
}

// Versions are the most recent versions of the configuration, newest first.
func (a *App) Versions(n int) ([]workspace.Version, error) {
	if a.SystemConfig == "" {
		return nil, errNoConfig
	}
	return workspace.History(a.Dir(), n)
}

// errAgentVersions: going back to a version can bring back settings an agent
// may not change itself (Advanced ones, who can log in), so only people do it.
var errAgentVersions = fmt.Errorf("an agent cannot go back to a version on its own: that can bring back settings an agent may not change. Tell the user which version and why; they can go back in gennix (u, the history) or with gennix restore <version>")
