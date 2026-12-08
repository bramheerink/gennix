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
		go func() { done <- fingerprintOf(t.Context(), Source{Kind: "flake", Expr: "x", Dir: dir}).key }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("cacheKey(%q) walks too much", dir)
		}
	}
}

// TestFingerprintKey: what changes the answer changes the key, and only that.
func TestFingerprintKey(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "cfg")
	shared := filepath.Join(root, "shared")
	os.MkdirAll(dir, 0o755)
	os.MkdirAll(shared, 0o755)
	w := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	main := filepath.Join(dir, "configuration.nix")
	w(main, "{ ... }: { imports = [ ../shared/common.nix ]; environment.etc.x.source = ./x.conf; }\n")
	w(filepath.Join(dir, "x.conf"), "a = 1\n")
	w(filepath.Join(shared, "common.nix"), "{ ... }: { networking.hostName = \"box\"; }\n")
	src := Source{Kind: "channel", Expr: "x", Dir: dir}
	key := func() fingerprint { return fingerprintOf(t.Context(), src) }
	k0 := key()
	if len(k0.impure) != 0 {
		t.Fatalf("a plain configuration is pure: %v", k0.impure)
	}
	// a comment and other layout: same answer
	w(main, "# laptop\n{ ... }:\n{\n  imports = [ ../shared/common.nix ]; # shared\n  environment.etc.x.source = ./x.conf;\n}\n")
	if key().key != k0.key {
		t.Error("a comment or new layout must not change the key")
	}
	w(filepath.Join(shared, "common.nix"), "{ ... }:\n{\n  # name\n  networking.hostName = \"box\";\n}\n")
	if key().key != k0.key {
		t.Error("… nor in a file outside the folder")
	}
	// a value, a file it reads, a file outside the folder: another answer
	for _, change := range []func(){
		func() { w(filepath.Join(dir, "x.conf"), "a = 2\n") },
		func() { w(filepath.Join(shared, "common.nix"), "{ ... }: { networking.hostName = \"box2\"; }\n") },
		func() {
			w(main, "{ ... }: { imports = [ ../shared/common.nix ]; environment.etc.y.source = ./x.conf; }\n")
		},
	} {
		before := key().key
		change()
		if key().key == before {
			t.Error("a change in meaning must change the key")
		}
	}
	// the expression is part of the key, not of the inputs
	k1 := key()
	src.Expr = "y"
	if k2 := key(); k2.key == k1.key || k2.files != k1.files {
		t.Error("the expression changes the key, not the inputs")
	}
	// an unpinned fetch is impure
	w(main, "{ ... }: let s = builtins.fetchGit { url = \"https://example.org/x\"; }; in { }\n")
	if len(key().impure) == 0 {
		t.Error("an unpinned fetchGit must make it impure")
	}
}
