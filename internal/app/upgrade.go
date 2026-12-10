package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"gennix/internal/nixedit"
	"gennix/internal/nixexpr"
	"gennix/internal/nixos"
	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
	"gennix/internal/release"
	"gennix/internal/workspace"
)

// Moving a configuration to newer NixOS code: an update (the newest revision
// of the release it is on: security fixes) or an upgrade (the next release).
// PrepareUpgrade changes only the configuration's files, and only after
// checking them against the new code; the flow (internal/flow) builds, tries
// and keeps it, and only then points root's channel at it. Everything a
// release changes that gennix can see is reported first:
//
//   - option names that were renamed are renamed in your files (the old names
//     still work for a while, with a warning);
//   - removed options and packages make the check fail, with the reason;
//   - the release notes' "backward incompatibilities" that concern a service
//     or package this machine uses;
//   - Home Manager moves to the matching release;
//   - system.stateVersion stays (it is not a version to upgrade);
//   - one release at a time, as NixOS supports.

// Upgrade is a prepared move to other NixOS code. Its file changes are on
// disk but not saved; call Undo to put the files back.
type Upgrade struct {
	Kind     string // channel | flake
	Major    bool   // to the next release
	From, To string // releases: nixos-26.11.937.dd3cfcafd316 → nixos-26.11.1344.c8885d2a398f
	FromVer  string // 26.11
	ToVer    string // 27.05
	Channel  string // the channel the configuration follows afterwards: nixos-27.05
	// ChannelURL: what root's nixos channel is pointed at once the new system
	// is kept (channel configurations).
	ChannelURL string
	Nixpkgs    string // the new NixOS code (a store path)

	Renamed  []string // option names renamed in your files
	Edited   []string // other changes (Home Manager, flake inputs)
	Manual   []string // what gennix cannot change for you
	Notes    []string // release notes that concern this machine
	Problems []string // reasons it cannot go ahead
	Report   string   // the check against the new code
	OK       bool     // the configuration is valid with the new code

	// New is the configuration as seen with the new code (for building it).
	New *App

	dir  string
	orig map[string][]byte // files before, nil content: did not exist
}

// ErrUpToDate: there is nothing newer to move to.
type ErrUpToDate struct{ Msg string }

func (e ErrUpToDate) Error() string { return e.Msg }

// Undo puts the files back as they were before PrepareUpgrade.
func (u *Upgrade) Undo() {
	for p, b := range u.orig {
		if b == nil {
			os.Remove(p)
		} else {
			nixedit.WriteFile(p, b)
		}
	}
	u.orig = nil
}

func (u *Upgrade) save(p string) {
	if _, ok := u.orig[p]; ok {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		b = nil
	}
	u.orig[p] = b
}

func (u *Upgrade) write(p string, b []byte) error {
	u.save(p)
	return nixedit.WriteFile(p, b)
}

// Message is the commit message for the upgrade.
func (u *Upgrade) Message() string {
	if u.Major {
		return fmt.Sprintf("Upgrade to NixOS %s (from %s)", u.ToVer, u.FromVer)
	}
	return fmt.Sprintf("Update NixOS %s (%s → %s)", u.ToVer, short(u.From), short(u.To))
}

func short(rel string) string {
	if r := release.Find(rel); r != "" {
		return strings.TrimPrefix(r, "nixos-")
	}
	if len(rel) > 12 {
		return rel[:12]
	}
	return rel
}

// String is the report shown before anything is saved.
func (u *Upgrade) String() string {
	var b strings.Builder
	what := "Update"
	if u.Major {
		what = "Upgrade"
	}
	fmt.Fprintf(&b, "%s: NixOS %s → %s\n", what, short(u.From), short(u.To))
	if u.Major {
		fmt.Fprintf(&b, "  NixOS %s gets security fixes until %s.\n", u.ToVer, release.EOL(u.ToVer).Format("2 January 2006"))
	}
	list := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n%s\n", title)
		for _, it := range items {
			fmt.Fprintf(&b, "  %s\n", strings.ReplaceAll(it, "\n", "\n    "))
		}
	}
	list("Changed in your files:", append(slices.Clone(u.Renamed), u.Edited...))
	list("Look at this yourself:", u.Manual)
	if u.Major {
		if len(u.Notes) > 0 {
			list(fmt.Sprintf("From the NixOS %s release notes, about what this machine uses:", u.ToVer), u.Notes)
		} else {
			fmt.Fprintf(&b, "\nNone of the NixOS %s release notes' incompatible changes mention a service or\npackage this machine uses.\n", u.ToVer)
		}
		fmt.Fprintf(&b, "  All release notes: https://nixos.org/manual/nixos/stable/release-notes#sec-release-%s\n", u.ToVer)
		b.WriteString("\nsystem.stateVersion stays as it is: it records the release this machine was\ninstalled with, so services keep reading their data the same way.\n")
	}
	if u.Report != "" {
		fmt.Fprintf(&b, "\nCheck against the new NixOS code:\n%s", indent(u.Report, "  "))
	}
	list("Cannot go ahead:", u.Problems)
	return b.String()
}

func indent(s, pre string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = pre + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// fresh is a.App for other NixOS code: same configuration, its own caches.
func (a *App) fresh(nixpkgs, channel string) *App {
	return &App{Nixpkgs: nixpkgs, Channel: channel, SystemConfig: a.SystemConfig, ConfigName: a.ConfigName,
		Untrusted: a.Untrusted, Advanced: a.Advanced, Agent: a.Agent, Host: a.Host, Root: a.Root,
		// deployed to another machine: a flake's host is not guessed from this one
		Remote: a.Remote}
}

// MinFreeStore is the free space an upgrade wants in /nix/store.
var MinFreeStore uint64 = 4 << 30

// PrepareUpgrade moves the configuration's files to the newest NixOS code:
// of the next release (major) or of the release it is on. The caller holds
// the edit lock (HoldEdits). On success the files are changed but not saved;
// on error nothing is changed.
func (a *App) PrepareUpgrade(ctx context.Context, major bool) (*Upgrade, error) {
	if err := a.writable(); err != nil {
		return nil, err
	}
	t := a.Target(ctx)
	if err := t.Allowed(); err != nil {
		return nil, err
	}
	u := &Upgrade{Kind: t.Kind, Major: major, dir: a.Dir(), orig: map[string][]byte{}}
	ok := false
	defer func() {
		if !ok {
			u.Undo()
		}
	}()

	// 1. where the configuration is now
	var curRev string
	if t.Kind == "flake" {
		ref, rev, err := flakeNixpkgs(a.Dir())
		if err != nil {
			return nil, err
		}
		curRev = rev
		u.Channel = ref
		u.From = ref + "@" + rev[:min(12, len(rev))]
		u.FromVer = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(ref, "nixos-"), "nixpkgs-"), "-small")
	} else {
		p := a.nixpkgsPath(ctx)
		if p == "" {
			return nil, fmt.Errorf("cannot find the NixOS code this configuration builds with (<nixpkgs>); is root's nixos channel set up?")
		}
		u.FromVer = readTrim(filepath.Join(p, ".version"))
		curRev = readTrim(filepath.Join(p, ".git-revision"))
		if u.FromVer == "" || curRev == "" {
			return nil, fmt.Errorf("%s does not say which NixOS release it is", p)
		}
		u.From = release.Local(p)
		if u.From == "" {
			u.From = "nixos-" + u.FromVer + "." + curRev[:12]
		}
		u.Channel = "nixos-" + u.FromVer
		if strings.Contains(readTrim(filepath.Join(p, ".version-suffix")), "pre") {
			u.Channel = "nixos-unstable"
		}
	}
	unstable := u.Channel == "nixos-unstable" || u.Channel == "nixpkgs-unstable" || release.Next(u.FromVer) == ""
	u.ToVer = u.FromVer

	// 2. where it goes
	if major {
		if unstable {
			return nil, fmt.Errorf("%s has no releases to upgrade between; it moves on with every update (gennix update)", u.Channel)
		}
		u.ToVer = release.Next(u.FromVer)
		u.Channel = strings.Replace(u.Channel, u.FromVer, u.ToVer, 1)
	}
	rel, url, err := release.Resolve(ctx, u.Channel)
	if err == release.ErrNotOut {
		if major {
			return nil, ErrUpToDate{fmt.Sprintf("NixOS %s is not out yet (expected in %s). NixOS %s gets security fixes until %s; keep it current with: gennix update",
				u.ToVer, release.Due(u.ToVer), u.FromVer, release.EOL(u.FromVer).Format("2 January 2006"))}
		}
		return nil, fmt.Errorf("channels.nixos.org does not know %s", u.Channel)
	}
	if err != nil {
		return nil, err
	}
	u.To, u.ChannelURL = rel, ChannelURLBase+"/"+u.Channel
	if !major && strings.HasSuffix(rel, "."+curRev[:min(12, len(curRev))]) {
		msg := fmt.Sprintf("NixOS %s is up to date (%s).", u.FromVer, short(rel))
		if n := release.Next(u.FromVer); n != "" && !unstable {
			if _, _, err := release.Resolve(ctx, "nixos-"+n); err == nil {
				msg += fmt.Sprintf(" NixOS %s is out: gennix upgrade", n)
			}
		}
		return nil, ErrUpToDate{msg}
	}
	if f := freeBytes("/nix/store"); f > 0 && f < MinFreeStore {
		u.Problems = append(u.Problems, fmt.Sprintf("only %.1f GB free in /nix/store; a new release needs several GB. Free space with: sudo nix-collect-garbage --delete-older-than 14d", float64(f)/(1<<30)))
	}

	// 3. the new code, and the configuration's own references to the release
	if t.Kind == "flake" {
		if err := u.moveFlake(ctx, a); err != nil {
			return nil, err
		}
	} else {
		if u.Nixpkgs, err = fetchRelease(ctx, url, rel); err != nil {
			return nil, err
		}
	}
	if err := u.moveHomeManager(ctx, a); err != nil {
		return nil, err
	}
	u.New = a.fresh(u.Nixpkgs, u.Channel)
	if t.Kind == "flake" {
		// the flake's own nixpkgs, for the renamed options and release notes
		// (a flake ignores -I nixpkgs)
		if p, err := evalString(ctx, u.New.Target(ctx), "{ sys }: toString sys.pkgs.path"); err == nil {
			u.Nixpkgs, u.New.Nixpkgs = p, p
		}
	}
	u.oldReferences(a)

	// 4. renamed options, as the new code names them
	if u.Nixpkgs != "" {
		if deps, err := optindex.Deprecations(ctx, u.Channel+"-"+short(u.To), u.Nixpkgs); err == nil {
			if err := u.rename(a, deps); err != nil {
				return nil, err
			}
		}
	}

	// 5. the check, with the new code
	report, valid, err := u.New.Verify(ctx)
	if err != nil {
		return nil, err
	}
	u.Report, u.OK = report, valid
	if !valid {
		u.Problems = append(u.Problems, "the configuration is not valid with the new NixOS code (see the check above)")
	}
	if major && u.Nixpkgs != "" {
		u.Notes = u.New.releaseNotes(ctx, u.Nixpkgs, u.ToVer)
	}
	ok = true
	return u, nil
}

// fetchRelease downloads a release's NixOS code (a variable for tests).
var fetchRelease = release.Fetch

// ChannelURLBase: root's channel follows channels.nixos.org/<channel>.
var ChannelURLBase = release.ChannelBase

func readTrim(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

func freeBytes(path string) uint64 {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return 0
	}
	return st.Bavail * uint64(st.Bsize)
}

// flakeNixpkgs: the release branch a flake's nixpkgs input follows, and the
// revision its lock file pins.
func flakeNixpkgs(dir string) (ref, rev string, err error) {
	b, err := os.ReadFile(filepath.Join(dir, "flake.lock"))
	if err != nil {
		return "", "", fmt.Errorf("the flake has no flake.lock yet; run: gennix flake update")
	}
	var lock struct {
		Root  string `json:"root"`
		Nodes map[string]struct {
			Inputs map[string]any `json:"inputs"`
			Locked struct {
				Rev string `json:"rev"`
			} `json:"locked"`
			Original struct {
				Repo, Ref string
			} `json:"original"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return "", "", err
	}
	name, _ := lock.Nodes[lock.Root].Inputs["nixpkgs"].(string)
	n, ok := lock.Nodes[name]
	if !ok || n.Original.Repo != "nixpkgs" || n.Locked.Rev == "" ||
		!strings.HasPrefix(n.Original.Ref, "nixos-") && !strings.HasPrefix(n.Original.Ref, "nixpkgs-") {
		return "", "", fmt.Errorf("the flake's nixpkgs input does not follow a NixOS release branch (github:NixOS/nixpkgs/nixos-…), so gennix cannot tell what is newer; update it with: gennix flake update")
	}
	return n.Original.Ref, n.Locked.Rev, nil
}

func nixFlake(ctx context.Context, dir string, args ...string) error {
	full := append([]string{"--extra-experimental-features", "nix-command flakes", "flake"}, args...)
	full = append(full, "--flake", workspace.FlakeRef(dir))
	out, err := exec.CommandContext(ctx, "nix", full...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("nix flake %s failed:\n%s", args[0], strings.TrimSpace(string(out)))
	}
	workspace.FlakeRef(dir) // stage a new flake.lock
	return nil
}

// moveFlake points the flake's release inputs (nixpkgs, Home Manager, …) at
// the new release and locks them; an update re-locks them on their branch.
func (u *Upgrade) moveFlake(ctx context.Context, a *App) error {
	flake := filepath.Join(a.Dir(), "flake.nix")
	u.save(flake)
	u.save(filepath.Join(a.Dir(), "flake.lock"))
	f, err := nixsrc.Parse(flake)
	if err != nil {
		return err
	}
	// the inputs that follow the release (nixpkgs, Home Manager release-26.11, …)
	type ed struct {
		s, e uint
		t    string
	}
	var eds []ed
	inputs := []string{"nixpkgs"}
	for _, bd := range f.Bindings {
		if len(bd.Segs) < 2 || bd.Segs[0] != "inputs" || bd.Segs[len(bd.Segs)-1] != "url" && len(bd.Segs) != 2 || bd.Kind != nixsrc.Literal {
			continue
		}
		s, ok := nixexpr.Unquote(bd.Value)
		if !ok {
			continue
		}
		n := retarget(s, u.FromVer, u.ToVer)
		if n == s {
			continue
		}
		if !slices.Contains(inputs, bd.Segs[1]) {
			inputs = append(inputs, bd.Segs[1])
		}
		if u.Major {
			eds = append(eds, ed{bd.Start, bd.End, nixexpr.Quote(n)})
			u.Edited = append(u.Edited, fmt.Sprintf("flake.nix: input %s → %s", bd.Segs[1], n))
		}
	}
	if u.Major {
		src := slices.Clone(f.Src)
		sort.Slice(eds, func(i, j int) bool { return eds[i].s > eds[j].s })
		for _, e := range eds {
			src = append(src[:e.s], append([]byte(e.t), src[e.e:]...)...)
		}
		if nf, err := nixsrc.ParseBytes(flake, src); err != nil || nf.HasError {
			return fmt.Errorf("internal error: changing flake.nix would produce invalid Nix; nothing was changed")
		}
		if err := u.write(flake, src); err != nil {
			return err
		}
		if err := nixFlake(ctx, a.Dir(), "lock"); err != nil {
			return err
		}
	} else {
		if err := nixFlake(ctx, a.Dir(), append([]string{"update"}, inputs...)...); err != nil {
			return err
		}
		u.Edited = append(u.Edited, fmt.Sprintf("flake.lock: %s → the newest of %s", strings.Join(inputs, ", "), u.Channel))
	}
	return nil
}

// retarget moves a reference to a release branch to the next release:
// nixos-26.11 → nixos-27.05, release-26.11 → release-27.05.
func retarget(s, from, to string) string {
	for _, p := range []string{"nixos-", "nixpkgs-", "release-"} {
		s = regexp.MustCompile(`\b`+regexp.QuoteMeta(p+from)+`\b`).ReplaceAllString(s, p+to)
	}
	return s
}

var hmTarball = regexp.MustCompile(`(home-manager/archive/(release-\d\d\.\d\d|master)\.tar\.gz"\s*;\s*sha256\s*=\s*")([^"]*)(")`)

// moveHomeManager: the pinned Home Manager download (gennix home init on a
// channel configuration) follows the release, with a fresh checksum.
func (u *Upgrade) moveHomeManager(ctx context.Context, a *App) error {
	if u.Kind == "flake" {
		return nil // an input of the flake: moveFlake
	}
	for _, p := range a.configFiles() {
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if regexp.MustCompile(`<home-manager[/>]`).Match(src) && u.Major {
			u.Manual = append(u.Manual, fmt.Sprintf("%s takes Home Manager from a channel (<home-manager>); move it along yourself:\n"+
				"sudo nix-channel --add https://github.com/nix-community/home-manager/archive/release-%s.tar.gz home-manager && sudo nix-channel --update", a.shortFile(p), u.ToVer))
		}
		m := hmTarball.FindSubmatchIndex(src)
		if m == nil {
			continue
		}
		branch := string(src[m[4]:m[5]])
		if u.Major && branch != "master" {
			branch = "release-" + u.ToVer
		}
		url := "https://github.com/nix-community/home-manager/archive/" + branch + ".tar.gz"
		out, err := exec.CommandContext(ctx, "nix-prefetch-url", "--unpack", url).Output()
		if err != nil {
			return fmt.Errorf("downloading Home Manager %s failed: %w", branch, err)
		}
		sum := strings.TrimSpace(string(out))
		if !regexp.MustCompile(`^[0-9a-z]{52}$|^sha256-[A-Za-z0-9+/=]{44}$`).MatchString(sum) {
			return fmt.Errorf("downloading Home Manager %s gave no checksum", branch)
		}
		next := repinHM(src, m, branch, sum)
		if nf, err := nixsrc.ParseBytes(p, next); err != nil || nf.HasError {
			return fmt.Errorf("internal error: changing the Home Manager download in %s would produce invalid Nix", p)
		}
		if string(next) == string(src) {
			continue
		}
		if err := u.write(p, next); err != nil {
			return err
		}
		u.Edited = append(u.Edited, fmt.Sprintf("%s: Home Manager → %s", a.shortFile(p), branch))
	}
	return nil
}

// configFiles: every .nix file of the configuration's own folder.
func (a *App) configFiles() []string {
	var out []string
	filepath.WalkDir(a.Dir(), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && p != a.Dir() && (d.Name() == ".git" || d.Name() == "result" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".nix") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// oldReferences notes text that still names the old release (pinned
// downloads, other branches) after the changes gennix made.
func (u *Upgrade) oldReferences(a *App) {
	if !u.Major {
		return
	}
	re := regexp.MustCompile(`\b(nixos|nixpkgs|release)-` + regexp.QuoteMeta(u.FromVer) + `\b`)
	for _, p := range a.configFiles() {
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(string(src), "\n") {
			if re.MatchString(line) && !strings.HasPrefix(strings.TrimSpace(line), "#") && !strings.Contains(line, "stateVersion") {
				u.Manual = append(u.Manual, fmt.Sprintf("%s:%d still names %s: %s", a.shortFile(p), i+1, u.FromVer, strings.TrimSpace(line)))
			}
		}
	}
}

// node is a binding or a block with its own attribute path in the source.
type node struct {
	f          *nixsrc.File
	segs       []string
	start, end uint // the whole binding
	line       int
}

// rename writes the new names of renamed options into the configuration's
// files, where the full option name is written out (services.x.y = …). An
// option set inside a block of a renamed parent is left for the user.
func (u *Upgrade) rename(a *App, deps map[string]optindex.Deprecated) error {
	files, err := nixsrc.Tree(a.SystemConfig)
	if err != nil {
		return err
	}
	lookup := func(segs []string) (optindex.Deprecated, bool) {
		for n := len(segs); n > 0; n-- {
			if d, ok := deps[strings.Join(segs[:n], ".")]; ok {
				return d, true
			}
		}
		return optindex.Deprecated{}, false
	}
	seenManual := map[string]bool{}
	for _, f := range files {
		if rel, err := filepath.Rel(a.Dir(), f.Path); err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		var nodes []node
		for _, bl := range f.Blocks {
			if bl.Segs != nil && bl.NodeEnd > bl.NodeStart {
				nodes = append(nodes, node{f, bl.Segs, bl.NodeStart, bl.NodeEnd, lineOf(f.Src, bl.NodeStart)})
			}
		}
		for _, bd := range f.Bindings {
			nodes = append(nodes, node{f, bd.Segs, bd.NodeStart, bd.NodeEnd, bd.Line})
		}
		// outer nodes first, so what is inside a renamed block is done with it
		sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].end-nodes[i].start > nodes[j].end-nodes[j].start })
		type ed struct {
			s, e uint
			t    string
		}
		var eds []ed
		var done [][2]uint
		inside := func(n node) bool {
			for _, d := range done {
				if n.start >= d[0] && n.end <= d[1] {
					return true
				}
			}
			return false
		}
		for _, n := range nodes {
			d, found := lookup(n.segs)
			if !found || inside(n) {
				continue
			}
			old := nixsrc.SplitPath(d.Path)
			if len(n.segs) < len(old) {
				continue // a block above the renamed option: its parts are looked at one by one
			}
			switch d.Kind {
			case "renamed", "alias":
			case "removed", "changed":
				if !seenManual[d.Path] {
					seenManual[d.Path] = true
					u.Manual = append(u.Manual, fmt.Sprintf("%s:%d %s", a.shortFile(f.Path), n.line, d.Explain()))
				}
				continue
			default:
				continue
			}
			eq := strings.IndexByte(string(f.Src[n.start:n.end]), '=')
			if eq < 0 {
				continue
			}
			attr := strings.TrimSpace(string(f.Src[n.start : n.start+uint(eq)]))
			newSegs := append(nixsrc.SplitPath(d.To), n.segs[len(old):]...)
			if !nixsrc.Equal(nixsrc.SplitPath(attr), n.segs) {
				if !seenManual[d.Path] {
					seenManual[d.Path] = true
					u.Manual = append(u.Manual, fmt.Sprintf("%s:%d %s was renamed to %s; it is set inside a block here, so rename it yourself (the old name still works for now)",
						a.shortFile(f.Path), n.line, d.Path, d.To))
				}
				continue
			}
			eds = append(eds, ed{n.start, n.start + uint(len(attr)), nixsrc.RenderPath(newSegs)})
			done = append(done, [2]uint{n.start, n.end})
			u.Renamed = append(u.Renamed, fmt.Sprintf("%s:%d %s → %s", a.shortFile(f.Path), n.line, strings.Join(n.segs, "."), strings.Join(newSegs, ".")))
		}
		if len(eds) == 0 {
			continue
		}
		sort.Slice(eds, func(i, j int) bool { return eds[i].s > eds[j].s })
		src := slices.Clone(f.Src)
		for _, e := range eds {
			src = slices.Concat(src[:e.s], []byte(e.t), src[e.e:])
		}
		if nf, err := nixsrc.ParseBytes(f.Path, src); err != nil || nf.HasError {
			return fmt.Errorf("internal error: renaming options in %s would produce invalid Nix; nothing was changed", f.Path)
		}
		if err := u.write(f.Path, src); err != nil {
			return err
		}
	}
	return nil
}

func lineOf(src []byte, pos uint) int { return strings.Count(string(src[:pos]), "\n") + 1 }

// --- release notes ----------------------------------------------------------

var (
	noteOpt   = regexp.MustCompile(`#opt-([A-Za-z0-9_.-]+[A-Za-z0-9_])`)
	noteCode  = regexp.MustCompile("`([^`\n]+)`")
	optLike   = regexp.MustCompile(`^[a-z][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+)+$`)
	wordLike  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]+$`)
	mdLink    = regexp.MustCompile(`\[([^\]]*)\]\(([^)]*)\)`)
	mdAnchor  = regexp.MustCompile(`\[\]\{#[^}]*\}|\{#[^}]*\}`)
	spaceRuns = regexp.MustCompile(`\s+`)
)

// deep namespaces: their modules sit one level further down
var deepNS = map[string]bool{"boot": true, "networking": true, "system": true, "nix": true, "environment": true,
	"users": true, "i18n": true, "security": true, "virtualisation": true, "hardware": false}

// Note is one release-note item with what it mentions.
type Note struct {
	Text     string
	Modules  []string // option prefixes (services.avahi)
	Packages []string // single names in code quotes
}

// ParseNotes reads the backward incompatibilities of a release notes file
// (nixos/doc/manual/release-notes/rl-2705.section.md).
func ParseNotes(md string) []Note {
	start := strings.Index(md, "## Backward Incompatibilities")
	if start < 0 {
		return nil
	}
	md = md[start:]
	if nl := strings.IndexByte(md, '\n'); nl >= 0 {
		md = md[nl+1:]
	}
	if end := strings.Index(md, "\n## "); end >= 0 {
		md = md[:end]
	}
	md = regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(md, "")
	var items []string
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "- ") {
			items = append(items, line[2:])
		} else if len(items) > 0 {
			items[len(items)-1] += "\n" + line
		}
	}
	var notes []Note
	for _, it := range items {
		n := Note{}
		seen := map[string]bool{}
		addMod := func(p string) {
			segs := strings.Split(p, ".")
			k := 2
			if deepNS[segs[0]] {
				k = 3
			}
			if len(segs) < k {
				return
			}
			m := strings.Join(segs[:k], ".")
			if !seen[m] {
				seen[m] = true
				n.Modules = append(n.Modules, m)
			}
		}
		for _, m := range noteOpt.FindAllStringSubmatch(it, -1) {
			addMod(m[1])
		}
		for _, m := range noteCode.FindAllStringSubmatch(it, -1) {
			c := strings.TrimSpace(m[1])
			switch {
			case optLike.MatchString(c):
				addMod(c)
			case wordLike.MatchString(c) && !seen["pkg:"+c]:
				seen["pkg:"+c] = true
				n.Packages = append(n.Packages, c)
			}
		}
		text := mdLink.ReplaceAllStringFunc(it, func(s string) string {
			m := mdLink.FindStringSubmatch(s)
			if m[1] != "" {
				return m[1]
			}
			return strings.TrimPrefix(m[2], "#opt-")
		})
		text = mdAnchor.ReplaceAllString(text, "")
		text = strings.TrimSpace(spaceRuns.ReplaceAllString(text, " "))
		if r := []rune(text); len(r) > 420 {
			text = string(r[:419]) + "…"
		}
		n.Text = text
		notes = append(notes, n)
	}
	return notes
}

const enabledNix = `{ sys, prefixes }:
let
  lib = sys.pkgs.lib;
  on = p: let r = builtins.tryEval (lib.attrByPath (lib.splitString "." p ++ [ "enable" ]) false sys.config == true); in r.success && r.value;
in builtins.filter on (builtins.fromJSON prefixes)`

// releaseNotes: the incompatible changes of release ver that concern a
// service this system runs (with the new code), an option set in its files,
// or a package it installs.
func (a *App) releaseNotes(ctx context.Context, nixpkgs, ver string) []string {
	b, err := os.ReadFile(filepath.Join(nixpkgs, "nixos/doc/manual/release-notes", "rl-"+strings.ReplaceAll(ver, ".", "")+".section.md"))
	if err != nil {
		return nil
	}
	notes := ParseNotes(string(b))
	var mods []string
	for _, n := range notes {
		mods = append(mods, n.Modules...)
	}
	slices.Sort(mods)
	mods = slices.Compact(mods)
	enabled := map[string]bool{}
	if len(mods) > 0 {
		js, _ := json.Marshal(mods)
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		if out, err := nixos.RunScript(ctx, a.Target(ctx), []byte(enabledNix), "prefixes", string(js)); err == nil {
			var on []string
			if json.Unmarshal(out, &on) == nil {
				for _, m := range on {
					enabled[m] = true
				}
			}
		}
	}
	set := a.userPaths()
	installed := map[string]bool{}
	for _, p := range a.Installed() {
		installed[p] = true
		installed[p[strings.LastIndexByte(p, '.')+1:]] = true
	}
	var out []string
	for _, n := range notes {
		why := ""
		for _, m := range n.Modules {
			if enabled[m] {
				why = m + " is on"
				break
			}
			for _, s := range set {
				if nixsrc.HasPrefix(s, strings.Split(m, ".")) {
					why = "you set " + m
					break
				}
			}
			if why != "" {
				break
			}
		}
		for _, p := range n.Packages {
			if why == "" && installed[p] {
				why = "you install " + p
			}
		}
		if why != "" {
			out = append(out, fmt.Sprintf("• (%s) %s", why, n.Text))
		}
	}
	return out
}

// repinHM replaces the branch and checksum of the Home Manager download that
// hmTarball matched at m, in place (the layout stays).
func repinHM(src []byte, m []int, branch, sum string) []byte {
	return slices.Concat(src[:m[4]], []byte(branch), src[m[5]:m[6]], []byte(sum), src[m[7]:])
}

// CheckUpgrade reports what an update (or, major, an upgrade) would change,
// and puts the files back: nothing is saved, built or deployed.
func (a *App) CheckUpgrade(ctx context.Context, major bool) (string, error) {
	defer a.lockEdits()()
	u, err := a.PrepareUpgrade(ctx, major)
	var up ErrUpToDate
	if errors.As(err, &up) {
		return up.Msg + "\n", nil
	}
	if err != nil {
		return "", err
	}
	u.Undo()
	cmd := "gennix update"
	if major {
		cmd = "gennix upgrade"
	}
	return u.String() + "\nNothing was changed. The user can do this with: " + cmd + " (it is built, tried and kept like a deploy).\n", nil
}
