// Package drift tells whether the running NixOS system is what the
// configuration builds now: "do I need a rebuild?".
//
// NixOS does not record this. gennix evaluates, read-only and without root,
// the store path of the system the configuration would build (the same
// expression a deploy builds) and compares it with /run/current-system, the
// default boot entry (/nix/var/nix/profiles/system) and the system the
// machine booted (/run/booted-system). Output paths are compared, not .drv
// files: different derivations can give the same system, and systems from
// images or other machines have no (local) derivation.
//
// Wrong answers are harmless (they only say "rebuild" or "up to date") but
// must be rare and never alarming: when the evaluation fails, the answer is
// "unknown", never "behind".
package drift

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"gennix/internal/nixsrc"
)

// States, from good to bad.
const (
	Current  = "current"   // running what the configuration builds
	Restart  = "restart"   // current, but booted with another kernel or initrd
	Testing  = "test"      // running it, but a restart goes back to another system
	NextBoot = "next-boot" // the default boot entry, not running yet
	Built    = "built"     // built, not applied
	Behind   = "behind"    // the configuration builds something else
	Other    = "other"     // another gennix configuration runs
	Unknown  = "unknown"   // could not tell
)

// Status is the answer, with the paths it is based on.
type Status struct {
	State   string `json:"state"`
	Message string `json:"message"`
	// LabelOnly: the configuration differs from what runs only in gennix's
	// version label (a saved version that changes nothing).
	LabelOnly bool   `json:"label_only,omitempty"`
	Running   string `json:"running"`
	Default   string `json:"default"`
	Booted    string `json:"booted"`
	Wanted    string `json:"wanted,omitempty"`
	RunConfig string `json:"running_config,omitempty"` // gennix configuration that runs, if any
	Error     string `json:"error,omitempty"`
	Cached    bool   `json:"cached,omitempty"`
	// Updates: is a newer NixOS release out than the nixpkgs in use (nil: not asked)
	Updates     *Update `json:"updates,omitempty"`
	UpdateError string  `json:"update_error,omitempty"`
	// Links: for another machine, the real paths of its systems' files
	// ("<system>/kernel" → store path), read there; nil: read them here
	Links map[string]string `json:"-"`
}

// Paths of the machine; variables for tests.
var (
	RunningLink = "/run/current-system"
	DefaultLink = "/nix/var/nix/profiles/system"
	BootedLink  = "/run/booted-system"
)

// TTL bounds how long an evaluation is reused for unchanged files: a
// configuration may fetch unpinned sources (fetchGit on a branch) that move
// on by themselves, like Nix's own tarball-ttl.
var TTL = time.Hour

// A Source says how to evaluate the system a configuration builds.
type Source struct {
	Kind string // "channel" or "flake"
	// Expr is a Nix expression for the system (a toplevel derivation),
	// evaluated with Args (e.g. -I nixpkgs=…). For flakes it may use
	// builtins.getFlake.
	Expr string
	// Installable, for flakes, instead of Expr: ref#attr of the toplevel
	// (nixos-rebuild's /etc/nixos#nixosConfigurations.<host>…).
	Installable string
	Args        []string
	// Dir is the folder whose files the evaluation reads (the cache key).
	Dir string
}

// Machine reads what runs, what boots next and what booted.
func Machine() Status {
	return Status{Running: real(RunningLink), Default: real(DefaultLink), Booted: real(BootedLink)}
}

// Compare evaluates src (cached unless force) and says how the machine
// relates to it.
func Compare(ctx context.Context, src Source, force bool) Status {
	return CompareWith(ctx, src, force, Machine())
}

// CompareWith is Compare for a machine read elsewhere (another machine).
func CompareWith(ctx context.Context, src Source, force bool, s Status) Status {
	if s.Running == "" {
		return Unsure(s, "this machine does not run NixOS (no /run/current-system)")
	}
	wanted, cached, err := EvalCached(ctx, src, force)
	if err != nil {
		return Unsure(s, err.Error())
	}
	s.Wanted, s.Cached = wanted, cached
	Classify(&s)
	return s
}

// Classify compares the evaluated system with what runs, what boots next and
// what booted.
func Classify(s *Status) {
	runs := s.Running == s.Wanted || isSpecialisation(s.Wanted, s.Running)
	switch {
	case runs && s.Default != s.Wanted && !isSpecialisation(s.Wanted, s.Default):
		s.State, s.Message = Testing, "running, but not the default: a restart goes back to another system"
	case runs && s.Booted != "" && kernelDiffers(s.Booted, s.Running, s.resolve):
		// the running kernel is not the one this system has: newly needed
		// kernel modules cannot load until a restart
		s.State, s.Message = Restart, "up to date; restart to use the new kernel"
	case runs && s.Booted != "" && len(bootDiffers(s.Booted, s.Running, s.resolve)) > 0:
		// only the early boot files differ: nothing waits now, the next start
		// simply uses them
		s.State, s.Message = Current, "up to date (the next start uses new early boot files)"
	case runs:
		s.State, s.Message = Current, "up to date"
	case s.Default == s.Wanted:
		s.State, s.Message = NextBoot, "ready: starts at the next restart"
	case exists(s.Wanted):
		s.State, s.Message = Built, "built but not applied"
	default:
		s.State, s.Message = Behind, "your configuration differs from what runs: deploy to apply it"
	}
}

// isSpecialisation: sys is one of the specialisations of top.
func isSpecialisation(top, sys string) bool {
	if top == "" || sys == "" {
		return false
	}
	entries, err := os.ReadDir(filepath.Join(top, "specialisation"))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if real(filepath.Join(top, "specialisation", e.Name())) == sys {
			return true
		}
	}
	return false
}

// bootDiffers: the booted system started another kernel, initrd or kernel
// modules than the running one has.
func bootDiffers(booted, running string, real func(string) string) []string {
	if booted == running {
		return nil
	}
	var out []string
	for _, f := range []struct{ file, words string }{{"kernel", "kernel"}, {"initrd", "initrd (early boot files)"}, {"kernel-modules", "kernel modules"}} {
		if real(filepath.Join(booted, f.file)) != real(filepath.Join(running, f.file)) {
			out = append(out, f.words)
		}
	}
	if len(out) == 3 || len(out) == 2 && out[0] == "kernel" {
		return []string{"kernel"} // a new kernel brings its own initrd and modules
	}
	return out
}

// resolve is the real path of a file of one of the machine's systems.
func (s *Status) resolve(p string) string {
	if s.Links != nil {
		return s.Links[p]
	}
	return real(p)
}

// Unsure: the answer when the evaluation failed (never "behind").
func Unsure(s Status, why string) Status {
	s.State, s.Message, s.Error = Unknown, "could not tell whether a rebuild is needed", why
	return s
}

func real(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return r
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return p != "" && err == nil
}

// --- evaluation and cache -----------------------------------------------------

// Timeout bounds one evaluation (a slow network fetch must not hang).
var Timeout = 2 * time.Minute

var mu sync.Mutex // one evaluation at a time

// EvalCached evaluates the store path of src, reusing an earlier answer when
// its fingerprint (see fingerprintOf) is the same: for PureTTL, or TTL when
// the configuration reads things gennix cannot see.
func EvalCached(ctx context.Context, src Source, force bool) (string, bool, error) {
	mu.Lock()
	defer mu.Unlock()
	fp := fingerprintOf(ctx, src)
	cache := loadCache()
	if e, ok := cache[fp.key]; ok && !force && !fp.partial && e.Path != "" && time.Since(e.At) < e.ttl() {
		return e.Path, true, nil
	}
	path, err := Eval(ctx, src)
	if err != nil {
		return "", false, err
	}
	// stored only when the files are still what was fingerprinted: a file
	// saved during the evaluation would file this answer under the old key
	if !fp.partial && fingerprintOf(ctx, src).key == fp.key {
		cache[fp.key] = entry{Path: path, At: time.Now(), Files: fp.files, Impure: len(fp.impure) > 0}
		saveCache(cache)
	}
	return path, false, nil
}

// Remember records the system src evaluates to when it is known otherwise
// (a deploy just built it, with the configuration locked against changes),
// so the next check needs no evaluation.
func Remember(ctx context.Context, src Source, path string) {
	mu.Lock()
	defer mu.Unlock()
	fp := fingerprintOf(ctx, src)
	if fp.partial {
		return
	}
	cache := loadCache()
	cache[fp.key] = entry{Path: path, At: time.Now(), Files: fp.files, Impure: len(fp.impure) > 0}
	saveCache(cache)
}

// Known: the remembered system of src, if its inputs did not change (no
// evaluation).
func Known(ctx context.Context, src Source) (string, bool) {
	mu.Lock()
	defer mu.Unlock()
	fp := fingerprintOf(ctx, src)
	if e, ok := loadCache()[fp.key]; ok && !fp.partial && e.Path != "" && time.Since(e.At) < e.ttl() {
		return e.Path, true
	}
	return "", false
}

// Impurities says why src's answer can change without a visible change
// (for gennix status --why).
func Impurities(ctx context.Context, src Source) []string { return fingerprintOf(ctx, src).impure }

// Eval evaluates the store path of a system expression, read-only: nothing
// is built or written to the store (configurations that need a build during
// evaluation fail instead), and at low priority.
func Eval(ctx context.Context, src Source) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	// nix-instantiate --eval is read-only by default; for flakes (getFlake)
	// nix eval needs --read-only to stay so
	nixEval := []string{"-n", "19", "nix", "--extra-experimental-features", "nix-command flakes", "eval", "--read-only", "--raw"}
	var args []string
	switch {
	case src.Installable != "":
		// like nixos-rebuild: a pure flake evaluation; the lock file is never written
		args = append(append(nixEval, "--no-write-lock-file", src.Installable+".outPath"), src.Args...)
	case src.Kind == "flake":
		args = append(append(nixEval, "--impure", "--expr", "("+src.Expr+").outPath"), src.Args...)
	default:
		args = append([]string{"-n", "19", "nix-instantiate", "--eval", "-E", "(" + src.Expr + ").outPath"}, src.Args...)
	}
	cmd := exec.CommandContext(ctx, "nice", args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := lastLine(errb.String())
		if ctx.Err() != nil {
			msg = "evaluating took too long"
		}
		return "", fmt.Errorf("%s", msg)
	}
	p := strings.Trim(strings.TrimSpace(out.String()), `"`)
	if !strings.HasPrefix(p, "/nix/store/") {
		return "", fmt.Errorf("unexpected evaluation result %q", p)
	}
	return p, nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "warning:") {
			return strings.TrimPrefix(l, "error: ")
		}
	}
	return "evaluation failed"
}

// A fingerprint covers everything the evaluation reads that gennix can see,
// so that equal fingerprints mean an equal result and the evaluation (about
// seven seconds: Nix rebuilds the whole graph of ten thousand derivations
// every time) can be skipped:
//
//   - the expression and its arguments;
//   - nixpkgs and every other <name> on the search path (NIX_PATH, -I), by
//     their store paths, which never change;
//   - the configuration's files, byte for byte, symlinks by their targets
//     (Nix files too: their own text can end up in the system, e.g. through
//     copySystemConfiguration or "${./.}", so even a comment counts);
//   - files and folders outside the configuration that its code names.
//
// What it cannot see makes it impure: an unpinned fetchGit, getEnv,
// currentTime, a path built while evaluating. Impure answers are reused for
// TTL only; pure ones for PureTTL (a safety net, not a guess).
type fingerprint struct {
	key     string   // the whole evaluation
	files   string   // only the inputs (without the expression)
	impure  []string // why it may change without a visible change
	partial bool     // not everything was hashed: never reuse or store an answer
}

// PureTTL bounds reuse of a pure answer anyway (a day): a background check
// re-evaluates then, the shown answer stays instant.
var PureTTL = 24 * time.Hour

// maxFiles bounds how much is hashed: never more than a configuration
// plausibly has.
const maxFiles = 5000

func fingerprintOf(ctx context.Context, src Source) fingerprint {
	in := sha256.New()
	var impure []string
	fmt.Fprintln(in, "fingerprint v3")
	partial := false
	fmt.Fprintln(in, "NIX_PATH", os.Getenv("NIX_PATH"))
	search := map[string]bool{"nixpkgs": src.Kind != "flake"}
	files := 0
	seen := map[string]bool{}
	var queue []string
	// hashFile adds one file byte for byte (a symlink by its target), and
	// for Nix what its code reads besides
	hashFile := func(p string) {
		if files++; files > maxFiles || seen[p] {
			return
		}
		seen[p] = true
		b, err := os.ReadFile(p)
		if err != nil {
			// e.g. a file only root may read: its size and change time still
			// show that it changed
			if st, err := os.Stat(p); err == nil {
				fmt.Fprintln(in, "unreadable", p, st.Size(), st.ModTime().UnixNano(), changeTime(st))
			} else {
				fmt.Fprintln(in, "missing", p)
			}
			return
		}
		fmt.Fprintln(in, "file", p, len(b))
		in.Write(b)
		if !strings.HasSuffix(p, ".nix") {
			return
		}
		// relative paths count from the link and from its target: which one
		// Nix uses depends on how the file was reached
		at := []string{p}
		if r := real(p); r != "" && r != p {
			at = append(at, r)
		}
		for i, q := range at {
			r, err := nixsrc.RefsOf(q, b)
			if err != nil || r.HasError {
				continue // evaluating it fails: no answer gets cached
			}
			queue = append(queue, r.Paths...)
			for _, s := range r.Search {
				search[s] = true
			}
			if i == 0 {
				for _, why := range r.Impure {
					impure = append(impure, filepath.Base(p)+": "+why)
				}
			}
		}
	}
	// hashTree adds a folder (configuration, or one its code names)
	hashTree := func(dir string) {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if files > maxFiles {
				return filepath.SkipAll
			}
			if err != nil {
				// a folder it cannot read: the hash would miss it
				partial = true
				impure = append(impure, "cannot read "+p)
				return filepath.SkipAll
			}
			// build results (nix-build's result links) and git's own files
			if p != dir && (d.Name() == ".git" || d.Name() == "result" || strings.HasPrefix(d.Name(), "result-")) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			switch {
			case d.Type().IsRegular():
				hashFile(p)
			case d.Type()&fs.ModeSymlink != 0:
				// followed, as Nix does: a linked file counts by its
				// content, a linked folder joins the queue (seen stops loops)
				if st, err := os.Stat(p); err != nil {
					fmt.Fprintln(in, "broken link", p)
				} else if st.IsDir() {
					fmt.Fprintln(in, "link", p, real(p))
					queue = append(queue, real(p))
				} else {
					hashFile(p)
				}
			}
			return nil
		})
	}
	// only a real configuration folder: never /, never the store; a folder
	// that is a link (/etc/nixos → ~/dotfiles) counts as its target
	inDir := func(p string) bool { return false }
	dir := src.Dir
	if r := real(dir); r != "" {
		dir = r
	}
	if filepath.IsAbs(dir) && filepath.Clean(dir) != "/" && !strings.HasPrefix(dir, "/nix/store") {
		dir := filepath.Clean(dir)
		inDir = func(p string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }
		hashTree(dir)
	} else if src.Dir != "" {
		impure = append(impure, "the configuration folder "+src.Dir+" is not hashed")
	}
	// what the code names outside it, and what that names in turn
	for len(queue) > 0 && files <= maxFiles {
		p := queue[0]
		queue = queue[1:]
		if inDir(p) || seen[p] {
			continue
		}
		if strings.HasPrefix(p, "/nix/store/") {
			fmt.Fprintln(in, "store", p) // never changes
			seen[p] = true
			continue
		}
		st, err := os.Stat(p)
		switch {
		case err != nil:
			fmt.Fprintln(in, "missing", p)
			seen[p] = true
		case st.IsDir():
			seen[p] = true
			if filepath.Clean(p) == "/" || p == os.Getenv("HOME") {
				impure = append(impure, "names the folder "+p)
				continue
			}
			hashTree(p)
		default:
			hashFile(p)
		}
	}
	if files > maxFiles {
		impure = append(impure, fmt.Sprintf("more than %d files", maxFiles))
		partial = true
	}
	// the search path, by where it points now
	var names []string
	for s, on := range search {
		if on {
			names = append(names, s)
		}
	}
	sort.Strings(names)
	for _, s := range names {
		args := append([]string{"--find-file", s}, src.Args...)
		out, err := exec.CommandContext(ctx, "nix-instantiate", args...).Output()
		p := real(strings.TrimSpace(string(out)))
		switch {
		case err != nil || p == "":
			fmt.Fprintln(in, "search", s, "not found")
		case strings.HasPrefix(p, "/nix/store/"):
			fmt.Fprintln(in, "search", s, p)
		default:
			// a folder that can change (e.g. a checkout of nixpkgs)
			fmt.Fprintln(in, "search", s, p)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				if s == "nixpkgs" {
					impure = append(impure, "nixpkgs is the folder "+p+", not a fixed version")
				} else {
					hashTree(p)
				}
			} else if err == nil {
				hashFile(p)
			}
		}
	}
	files2 := hex.EncodeToString(in.Sum(nil))
	all := sha256.New()
	fmt.Fprintln(all, src.Kind, src.Expr, src.Installable, strings.Join(src.Args, " "), files2)
	return fingerprint{key: hex.EncodeToString(all.Sum(nil)), files: files2, impure: impure, partial: partial}
}

type entry struct {
	Path   string    `json:"path"`
	At     time.Time `json:"at"`
	Files  string    `json:"files,omitempty"`  // fingerprint of the inputs only
	Impure bool      `json:"impure,omitempty"` // reads what the fingerprint cannot see
}

func (e entry) ttl() time.Duration {
	if e.Impure || e.Files == "" {
		return TTL
	}
	return PureTTL
}

func cacheFile() string {
	dir, _ := os.UserCacheDir()
	return filepath.Join(dir, "gennix", "drift.json")
}

func loadCache() map[string]entry {
	m := map[string]entry{}
	if b, err := os.ReadFile(cacheFile()); err == nil {
		json.Unmarshal(b, &m)
	}
	for k, e := range m { // keep it small
		if time.Since(e.At) > 7*24*time.Hour {
			delete(m, k)
		}
	}
	return m
}

func saveCache(m map[string]entry) {
	b, _ := json.Marshal(m)
	f := cacheFile()
	os.MkdirAll(filepath.Dir(f), 0o755)
	tmp := fmt.Sprintf("%s.%d.tmp", f, os.Getpid())
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, f)
	}
}

// kernelDiffers: the machine runs another kernel (or kernel modules) than
// the running system has.
func kernelDiffers(booted, running string, real func(string) string) bool {
	for _, f := range []string{"kernel", "kernel-modules"} {
		if real(filepath.Join(booted, f)) != real(filepath.Join(running, f)) {
			return true
		}
	}
	return false
}

// changeTime is a file's ctime: it changes with every write, and unlike
// the modification time nobody can set it back.
func changeTime(st os.FileInfo) int64 {
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return s.Ctim.Sec*1e9 + s.Ctim.Nsec
	}
	return 0
}
