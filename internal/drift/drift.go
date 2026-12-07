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

	"gennix/internal/deploy"
	"gennix/internal/nixos"
	"gennix/internal/workspace"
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

// Check answers for configuration name (version head) evaluated as t.
// force skips the cache.
func Check(ctx context.Context, t nixos.Target, name, head string, force bool) Status {
	s := Status{Running: real(RunningLink), Default: real(DefaultLink), Booted: real(BootedLink)}
	if s.Running == "" {
		return unknown(s, "this machine does not run NixOS (no /run/current-system)")
	}
	if err := t.Allowed(); err != nil {
		return unknown(s, "not checked: this configuration has not been reviewed yet")
	}
	runName, runVer := deploy.ParseRevision(deploy.Revision(s.Running))
	s.RunConfig = runName
	if runName != "" && runName != name {
		s.State, s.Message = Other, fmt.Sprintf("the configuration %q runs, not this one", runName)
		return s
	}

	// what a deploy would build now; a system deployed outside gennix (e.g.
	// by nixos-rebuild from /etc/nixos) is compared with the plain system
	expr := t.Expr() + ".config.system.build.toplevel"
	if runName != "" {
		expr = workspace.SystemExpr(t, deploy.RevisionFor(name, head))
	}
	wanted, cached, err := evalCached(ctx, t, expr, force)
	if err != nil {
		return unknown(s, err.Error())
	}
	s.Wanted, s.Cached = wanted, cached
	classify(&s)

	// only gennix's version label differs? (a version that changes nothing)
	if s.State == Behind && runName != "" && runVer != "" && runVer != head {
		if same, _, err := evalCached(ctx, t, workspace.SystemExpr(t, deploy.RevisionFor(name, runVer)), force); err == nil && same == s.Running {
			s.LabelOnly = true
			s.State, s.Message = Current, "up to date (newer saved versions change nothing)"
			if s.Default != s.Running {
				s.State, s.Message = Testing, "running, but not the default: a restart goes back to another system"
			}
		}
	}
	return s
}

// classify compares the evaluated system with what runs, what boots next and
// what booted.
func classify(s *Status) {
	runs := s.Running == s.Wanted || isSpecialisation(s.Wanted, s.Running)
	switch {
	case runs && s.Default != s.Wanted && !isSpecialisation(s.Wanted, s.Default):
		s.State, s.Message = Testing, "running, but not the default: a restart goes back to another system"
	case runs && s.Booted != "" && len(bootDiffers(s.Booted, s.Running)) > 0:
		s.State, s.Message = Restart, "up to date; a restart loads the new "+strings.Join(bootDiffers(s.Booted, s.Running), " and ")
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

func unknown(s Status, why string) Status {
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

// evalCached evaluates expr's store path, reusing an earlier answer when
// nothing it depends on changed (the configuration's files, nixpkgs, the
// expression) and it is younger than TTL.
func evalCached(ctx context.Context, t nixos.Target, expr string, force bool) (string, bool, error) {
	mu.Lock()
	defer mu.Unlock()
	key := cacheKey(ctx, t, expr)
	cache := loadCache()
	if e, ok := cache[key]; ok && !force && time.Since(e.At) < TTL && e.Path != "" {
		return e.Path, true, nil
	}
	path, err := Eval(ctx, t, expr)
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
func Eval(ctx context.Context, t nixos.Target, expr string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	// nix-instantiate --eval is read-only by default; for flakes (getFlake)
	// nix eval needs --read-only to stay so
	args := append([]string{"-n", "19", "nix-instantiate", "--eval", "-E", "(" + expr + ").outPath"}, t.BuildArgs()...)
	if t.Kind == "flake" {
		args = append([]string{"-n", "19", "nix", "--extra-experimental-features", "nix-command flakes", "eval", "--read-only", "--impure", "--raw", "--expr", "(" + expr + ").outPath"}, t.BuildArgs()...)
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
func cacheKey(ctx context.Context, t nixos.Target, expr string) string {
	h := sha256.New()
	fmt.Fprintln(h, expr, strings.Join(t.BuildArgs(), " "))
	if t.Kind != "flake" {
		args := append([]string{"--find-file", "nixpkgs"}, t.BuildArgs()...)
		if out, err := exec.CommandContext(ctx, "nix-instantiate", args...).Output(); err == nil {
			fmt.Fprintln(h, real(strings.TrimSpace(string(out))))
		}
	}
	dir := filepath.Dir(t.Config)
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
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
	tmp := f + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, f)
	}
}
