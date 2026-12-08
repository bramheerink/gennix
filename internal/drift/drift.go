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
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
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
	s := Machine()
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
	case runs && s.Booted != "" && kernelDiffers(s.Booted, s.Running):
		// the running kernel is not the one this system has: newly needed
		// kernel modules cannot load until a restart
		s.State, s.Message = Restart, "up to date; restart to use the new kernel"
	case runs && s.Booted != "" && len(bootDiffers(s.Booted, s.Running)) > 0:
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
func bootDiffers(booted, running string) []string {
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
// nothing it depends on changed (the configuration's files, nixpkgs, the
// expression) and it is younger than TTL.
func EvalCached(ctx context.Context, src Source, force bool) (string, bool, error) {
	mu.Lock()
	defer mu.Unlock()
	key := cacheKey(ctx, src)
	cache := loadCache()
	if e, ok := cache[key]; ok && !force && time.Since(e.At) < TTL && e.Path != "" {
		return e.Path, true, nil
	}
	path, err := Eval(ctx, src)
	if err != nil {
		return "", false, err
	}
	cache[key] = entry{Path: path, At: time.Now()}
	saveCache(cache)
	return path, false, nil
}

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

// cacheKey covers what the evaluation depends on that gennix can see: the
// expression and arguments, nixpkgs (the channel's store path), and the
// content of the configuration's folder.
func cacheKey(ctx context.Context, src Source) string {
	h := sha256.New()
	fmt.Fprintln(h, src.Kind, src.Expr, src.Installable, strings.Join(src.Args, " "))
	if src.Kind != "flake" {
		args := append([]string{"--find-file", "nixpkgs"}, src.Args...)
		if out, err := exec.CommandContext(ctx, "nix-instantiate", args...).Output(); err == nil {
			fmt.Fprintln(h, real(strings.TrimSpace(string(out))))
		}
	}
	// only a real configuration folder: never / or the current folder, and
	// never more than a configuration plausibly has
	if !filepath.IsAbs(src.Dir) || filepath.Clean(src.Dir) == "/" || strings.HasPrefix(src.Dir, "/nix/store") {
		return hex.EncodeToString(h.Sum(nil))
	}
	files := 0
	filepath.WalkDir(src.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if files++; files > 5000 {
			return filepath.SkipAll
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "result") {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			if f, err := os.Open(p); err == nil {
				fmt.Fprintln(h, p)
				io.Copy(h, io.LimitReader(f, 16<<20))
				f.Close()
			}
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

type entry struct {
	Path string    `json:"path"`
	At   time.Time `json:"at"`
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
func kernelDiffers(booted, running string) bool {
	for _, f := range []string{"kernel", "kernel-modules"} {
		if real(filepath.Join(booted, f)) != real(filepath.Join(running, f)) {
			return true
		}
	}
	return false
}
