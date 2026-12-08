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
	// a value, a file it reads, a file outside the folder, and also a comment
	// (the text of a Nix file can end up in the system): another answer
	for _, change := range []func(){
		func() { w(main, "# laptop\n"+string(must(os.ReadFile(main)))) },
		func() {
			w(filepath.Join(shared, "common.nix"), "# shared\n{ ... }: { networking.hostName = \"box\"; }\n")
		},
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

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// TestFingerprintSymlinks: a configuration reached through links (a linked
// folder, a linked file, a linked subfolder) is hashed by what the links
// point to. The review's case: /etc/nixos as a link into dotfiles.
func TestFingerprintSymlinks(t *testing.T) {
	root := t.TempDir()
	dots := filepath.Join(root, "dotfiles")
	os.MkdirAll(filepath.Join(dots, "modules"), 0o755)
	w := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w(filepath.Join(dots, "configuration.nix"), "{ ... }: { imports = [ ./modules/ssh.nix ]; }\n")
	w(filepath.Join(dots, "modules", "ssh.nix"), "{ ... }: { services.openssh.enable = false; }\n")

	// 1. the whole folder is a link
	linkedDir := filepath.Join(root, "etc-nixos")
	os.Symlink(dots, linkedDir)
	// 2. a folder whose files are links
	linkedFiles := filepath.Join(root, "etc2")
	os.MkdirAll(linkedFiles, 0o755)
	os.Symlink(filepath.Join(dots, "configuration.nix"), filepath.Join(linkedFiles, "configuration.nix"))
	os.Symlink(filepath.Join(dots, "modules"), filepath.Join(linkedFiles, "modules"))

	for _, dir := range []string{linkedDir, linkedFiles} {
		src := Source{Kind: "channel", Expr: "x", Dir: dir}
		before := fingerprintOf(t.Context(), src)
		if before.partial {
			t.Fatalf("%s: partial", dir)
		}
		w(filepath.Join(dots, "modules", "ssh.nix"), "{ ... }: { services.openssh.enable = true; }\n")
		if fingerprintOf(t.Context(), src).key == before.key {
			t.Errorf("%s: a change behind a link must change the key", dir)
		}
		w(filepath.Join(dots, "modules", "ssh.nix"), "{ ... }: { services.openssh.enable = false; }\n")
	}

	// a build result link changes with every build and must not count
	src := Source{Kind: "channel", Expr: "x", Dir: dots}
	k := fingerprintOf(t.Context(), src).key
	os.Symlink("/nix/store/aaaa-nixos-system", filepath.Join(dots, "result"))
	if fingerprintOf(t.Context(), src).key != k {
		t.Error("a result link must not change the key")
	}
	// a link loop ends
	os.Symlink(dots, filepath.Join(dots, "modules", "loop"))
	done := make(chan bool)
	go func() { fingerprintOf(t.Context(), src); done <- true }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a link loop never ends")
	}
}

// TestUnreadableFileCounts: a file gennix may not read (root only) still
// changes the key when it changes.
func TestUnreadableFileCounts(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "configuration.nix"), []byte("{ ... }: { imports = [ ./wifi.nix ]; }\n"), 0o644)
	wifi := filepath.Join(dir, "wifi.nix")
	os.WriteFile(wifi, []byte("{ ... }: { }\n"), 0o600)
	os.Chmod(wifi, 0)
	src := Source{Kind: "channel", Expr: "x", Dir: dir}
	k := fingerprintOf(t.Context(), src).key
	os.Chmod(wifi, 0o600)
	os.WriteFile(wifi, []byte("{ ... }: { networking.wireless.enable = true; }\n"), 0o600)
	os.Chmod(wifi, 0)
	if fingerprintOf(t.Context(), src).key == k {
		t.Error("a change in an unreadable file must change the key")
	}
}
