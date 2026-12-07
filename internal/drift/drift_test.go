package drift

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestClassify: every state from the running, default, booted and wanted
// systems (fake systems in a temporary folder).
func TestClassify(t *testing.T) {
	dir := t.TempDir()
	sys := func(name, kernel, initrd string) string {
		p := filepath.Join(dir, name)
		os.MkdirAll(p, 0o755)
		// like NixOS: kernel and initrd link to store paths shared by systems
		for f, target := range map[string]string{"kernel": kernel, "initrd": initrd} {
			shared := filepath.Join(dir, "store-"+target)
			os.WriteFile(shared, []byte(target), 0o644)
			os.Symlink(shared, filepath.Join(p, f))
		}
		return p
	}
	a := sys("a", "k1", "i1")
	b := sys("b", "k1", "i1")
	oldKernel := sys("old", "k0", "i0")
	newInitrd := sys("initrd", "k1", "i0")
	// a has a specialisation "gaming"
	gaming := sys("a-gaming", "k1", "i1")
	os.MkdirAll(filepath.Join(a, "specialisation"), 0o755)
	os.Symlink(gaming, filepath.Join(a, "specialisation", "gaming"))
	missing := filepath.Join(dir, "not-built")

	for _, tc := range []struct {
		name                               string
		running, def, booted, wanted, want string
	}{
		{"up to date", a, a, a, a, Current},
		{"up to date, booted another generation with the same kernel", a, a, b, a, Current},
		{"restart for a new kernel", a, a, oldKernel, a, Restart},
		{"only a new initrd: nothing waits", a, a, newInitrd, a, Current},
		{"applied with test", a, b, a, a, Testing},
		{"default, not running yet", b, a, b, a, NextBoot},
		{"built, not applied", b, b, b, a, Built},
		{"behind", b, b, b, missing, Behind},
		{"a specialisation runs", gaming, a, gaming, a, Current},
	} {
		s := Status{Running: tc.running, Default: tc.def, Booted: tc.booted, Wanted: tc.wanted}
		Classify(&s)
		if s.State != tc.want {
			t.Errorf("%s: got %s (%s), want %s", tc.name, s.State, s.Message, tc.want)
		}
	}
}

// TestCacheKeyNeverWalksRoot: without a configuration folder the key must
// not read the whole disk.
func TestCacheKeyNeverWalksRoot(t *testing.T) {
	for _, dir := range []string{"", ".", "/", "/nix/store/x"} {
		done := make(chan string)
		go func() { done <- cacheKey(t.Context(), Source{Kind: "flake", Expr: "x", Dir: dir}) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("cacheKey(%q) walks too much", dir)
		}
	}
}
