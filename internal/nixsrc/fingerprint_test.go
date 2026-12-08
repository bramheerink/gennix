package nixsrc

import (
	"bytes"
	"strings"
	"testing"
)

func fpOf(t *testing.T, src string) Fingerprint {
	t.Helper()
	fp, err := FingerprintOf("/cfg/configuration.nix", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return fp
}

// TestFingerprint: comments and layout do not count; values, strings and
// the indentation inside ”…” blocks do.
func TestFingerprint(t *testing.T) {
	base := "{ config, pkgs, ... }:\n{\n  networking.hostName = \"box\";\n  services.foo.text = ''\n    a\n  '';\n}\n"
	same := []string{
		"# my laptop\n{ config, pkgs, ... }:\n{\n  # the name\n  networking.hostName = \"box\"; # here\n  services.foo.text = ''\n    a\n  '';\n}\n",
		"{config,pkgs,...}:{networking.hostName=\"box\";services.foo.text=''\n    a\n  '';}",
		"{ config, pkgs, ... }:\n{\n    networking.hostName   =   \"box\";\n\n\n  services.foo.text = ''\n    a\n  '';\n}\n/* the end */\n",
	}
	differ := []string{
		strings.Replace(base, `"box"`, `"box2"`, 1),
		strings.Replace(base, `"box"`, `"box "`, 1),
		strings.Replace(base, "    a\n", "      a\n", 1), // indentation inside the block is text
		strings.Replace(base, "hostName", "domain", 1),
	}
	b := fpOf(t, base).Tokens
	for _, s := range same {
		if !bytes.Equal(fpOf(t, s).Tokens, b) {
			t.Errorf("same meaning, other fingerprint:\n%s", s)
		}
	}
	for _, s := range differ {
		if bytes.Equal(fpOf(t, s).Tokens, b) {
			t.Errorf("other meaning, same fingerprint:\n%s", s)
		}
	}
}

// TestFingerprintRefs: named files, search paths and impure reads are found.
func TestFingerprintRefs(t *testing.T) {
	fp := fpOf(t, `{ pkgs, ... }:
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
		for _, p := range fp.Paths {
			found = found || p == want
		}
		if !found {
			t.Errorf("path %s not found in %v", want, fp.Paths)
		}
	}
	if len(fp.Search) != 1 || fp.Search[0] != "secrets" {
		t.Errorf("search: %v", fp.Search)
	}
	imp := strings.Join(fp.Impure, "\n")
	for _, want := range []string{"fetchGit without a fixed version (line 3)", "getEnv", "/data/${pkgs.system}.nix"} {
		if !strings.Contains(imp, want) {
			t.Errorf("impure: %q missing in\n%s", want, imp)
		}
	}
	if strings.Contains(imp, "line 4") || strings.Contains(imp, "line 5") || strings.Contains(imp, "modules/") {
		t.Errorf("pinned fetches and paths inside the folder are pure:\n%s", imp)
	}
}
