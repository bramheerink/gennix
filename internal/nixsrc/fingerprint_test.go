package nixsrc

import (
	"strings"
	"testing"
)

func refsOf(t *testing.T, src string) Refs {
	t.Helper()
	r, err := RefsOf("/cfg/configuration.nix", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestRefs: named files, search paths and impure reads are found.
func TestRefs(t *testing.T) {
	r := refsOf(t, `{ pkgs, ... }:
let
  a = builtins.fetchGit { url = "https://x/y"; };
  b = builtins.fetchGit { url = "https://x/y"; rev = "abc"; };
  c = builtins.fetchTarball { url = "https://x/z.tar.gz"; sha256 = "0abc"; };
  d = builtins.getEnv "HOME";
  e = import ./hw.nix;
  f = builtins.readFile "/etc/machine-info";
  g = import <secrets>;
  h = ../shared/common.nix;
  i = ./modules/${pkgs.system}.nix;
  j = /data/${pkgs.system}.nix;
in { }`)
	for _, want := range []string{"/cfg/hw.nix", "/etc/machine-info", "/shared/common.nix"} {
		found := false
		for _, p := range r.Paths {
			found = found || p == want
		}
		if !found {
			t.Errorf("path %s not found in %v", want, r.Paths)
		}
	}
	if len(r.Search) != 1 || r.Search[0] != "secrets" {
		t.Errorf("search: %v", r.Search)
	}
	imp := strings.Join(r.Impure, "\n")
	for _, want := range []string{"fetchGit without a fixed version (line 3)", "getEnv", "/data/${pkgs.system}.nix"} {
		if !strings.Contains(imp, want) {
			t.Errorf("impure: %q missing in\n%s", want, imp)
		}
	}
	if strings.Contains(imp, "line 4") || strings.Contains(imp, "line 5") || strings.Contains(imp, "modules/") {
		t.Errorf("pinned fetches and paths inside the folder are pure:\n%s", imp)
	}
}

// TestPins: only a real pin counts, and a fetcher under another name is
// never trusted (the review's cases).
func TestPins(t *testing.T) {
	for src, want := range map[string]bool{
		`builtins.fetchGit { url = "https://x/revolution.git"; }`:             false, // "rev" in the URL
		`builtins.fetchTarball { url = "https://x/hash-tools.tar.gz"; }`:      false,
		`builtins.fetchTarball "https://x/archive/main.tar.gz"`:               false,
		`builtins.fetchTree "github:x/y?rev=abc"`:                             true,
		`builtins.fetchGit { url = "https://x/y"; rev = "abc"; }`:             true,
		`builtins.fetchTarball { url = "u"; sha256 = "0abc"; }`:               true,
		`let f = builtins.fetchGit; in f { url = "https://x/y"; rev = "a"; }`: false, // aliased
		`let inherit (builtins) fetchGit; in fetchGit { url = "https://x"; }`: false,
		`with builtins; fetchTarball { url = "u"; sha256 = "0abc"; }`:         true,
	} {
		if pure := len(refsOf(t, src).Impure) == 0; pure != want {
			t.Errorf("%s: pure = %v, want %v (%v)", src, pure, want, refsOf(t, src).Impure)
		}
	}
}
