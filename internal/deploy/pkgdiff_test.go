package deploy

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffPackages(t *testing.T) {
	for in, want := range map[string][2]string{
		"htop-3.4.1":           {"htop", "3.4.1"},
		"python3-3.13.1":       {"python3", "3.13.1"},
		"xdg-utils-1.2.1":      {"xdg-utils", "1.2.1"},
		"man-pages-posix-2017": {"man-pages-posix", "2017"},
		"bash-interactive":     {"bash-interactive", ""},
	} {
		if n, v := splitName(in); n != want[0] || v != want[1] {
			t.Errorf("%s → %s %s", in, n, v)
		}
	}
	added, removed, updated := diffPackages(
		map[string]string{"git": "2.50", "nano": "8.4", "vim": "9.1"},
		map[string]string{"git": "2.51", "nano": "8.4", "htop": "3.4.1"})
	if strings.Join(added, ",") != "htop" || strings.Join(removed, ",") != "vim" || strings.Join(updated, ",") != "git 2.50 → 2.51" {
		t.Errorf("%v %v %v", added, removed, updated)
	}
	if a, r, u := diffPackages(nil, map[string]string{"git": "1"}); a != nil || r != nil || u != nil {
		t.Error("an unknown side must not read as changes")
	}
}

// TestSwPackages: the software of this machine's own systems, when it runs
// NixOS: two generations differ only in what was really added or changed.
func TestSwPackages(t *testing.T) {
	gens, _ := filepath.Glob("/nix/var/nix/profiles/system-*-link")
	if len(gens) < 1 {
		t.Skip("needs NixOS system generations")
	}
	cur := swPackages("/run/current-system")
	if len(cur) < 20 || cur["coreutils-full"] == "" && cur["coreutils"] == "" {
		t.Fatalf("%d packages: %v", len(cur), cur)
	}
	for n := range cur {
		if strings.Contains(n, "nixos-system") || strings.HasPrefix(n, "initrd") {
			t.Errorf("%s is part of the system, not its software", n)
		}
	}
	if a, r, u := diffPackages(cur, swPackages("/run/current-system")); len(a)+len(r)+len(u) > 0 {
		t.Errorf("a system differs from itself: %v %v %v", a, r, u)
	}
	t.Log(diffPackages(swPackages(gens[0]), cur))
}
