package nixos

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PathInfo tells who wins for one touched option path.
type PathInfo struct {
	Found       bool     `json:"found"`
	Path        []string `json:"path"`
	Option      string   `json:"option"`
	HighestPrio int      `json:"highestPrio"`
	Files       []string `json:"files"` // files that define the winning value
	ReadOnly    bool     `json:"readOnly"`
}

// CheckResult is the outcome of one thorough evaluation.
type CheckResult struct {
	DrvPath  string     `json:"drvPath"`
	Warnings []string   `json:"warnings"`
	Failed   []string   `json:"failed"` // failed assertions
	Paths    []PathInfo `json:"paths"`
	// Boot: the kernel and initrd the configuration boots (store paths)
	Boot struct {
		Kernel string `json:"kernel"`
		Initrd string `json:"initrd"`
	} `json:"boot"`
	Took time.Duration
}

// Err returns the failed assertions as an error, if any.
func (r *CheckResult) Err() error {
	if len(r.Failed) == 0 {
		return nil
	}
	return fmt.Errorf("NixOS reports problems with this configuration:\n- %s", strings.Join(r.Failed, "\n- "))
}

// Check evaluates the configuration, forces every touched option path (so a
// bad value cannot hide behind Nix's laziness) and reports who wins for each.
func Check(ctx context.Context, t Target, touched [][]string) (*CheckResult, error) {
	start := time.Now()
	dir, err := os.MkdirTemp("", "gennix-check-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	expr := filepath.Join(dir, "check.nix")
	if err := os.WriteFile(expr, checkNix, 0o644); err != nil {
		return nil, err
	}
	if touched == nil {
		touched = [][]string{}
	}
	tj, _ := json.Marshal(touched)
	out, err := run(ctx, t, "--eval", "--strict", "--json", expr, "--argstr", "touched", string(tj))
	if err != nil {
		return &CheckResult{Took: time.Since(start)}, err
	}
	var r CheckResult
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, err
	}
	r.Took = time.Since(start)
	return &r, nil
}

// Defines reports whether file is among the files that define the winning value.
func (p PathInfo) Defines(file string) bool {
	want := canonical(file)
	for _, f := range p.Files {
		if canonical(f) == want {
			return true
		}
	}
	return false
}

func canonical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// BootedLink is the system the machine started with.
var BootedLink = "/run/booted-system"

// RestartAfter says what the configuration would start differently from the
// system the machine booted: a new kernel or initrd only takes effect after a
// restart. Empty when nothing differs or it is unknown.
func (r *CheckResult) RestartAfter() string {
	if r == nil || r.Boot.Kernel == "" {
		return ""
	}
	booted := func(name string) string {
		p, err := os.Readlink(filepath.Join(BootedLink, name))
		if err != nil {
			return ""
		}
		parts := strings.SplitN(strings.TrimPrefix(p, "/nix/store/"), "/", 2)
		return "/nix/store/" + parts[0]
	}
	k := booted("kernel")
	if k == "" {
		return ""
	}
	if k != r.Boot.Kernel {
		if from, to := kernelVersion(k), kernelVersion(r.Boot.Kernel); from != "" && to != "" && from != to {
			return "a new Linux kernel (" + from + " → " + to + ")"
		}
		return "a new build of the Linux kernel"
	}
	if i := booted("initrd"); i != "" && r.Boot.Initrd != "" && i != r.Boot.Initrd {
		return "new early-boot files (initrd)"
	}
	return ""
}

// kernelVersion: "6.12.3" from /nix/store/<hash>-linux-6.12.3.
func kernelVersion(p string) string {
	name := filepath.Base(p)
	if i := strings.Index(name, "-linux-"); i >= 0 {
		return strings.SplitN(name[i+len("-linux-"):], "-", 2)[0]
	}
	return ""
}
