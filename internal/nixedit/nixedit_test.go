package nixedit

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestEnsureArg: pkgs is added where people write it.
func TestEnsureArg(t *testing.T) {
	for in, want := range map[string]string{
		"{ config, ... }:\n{ }\n":                "{ config, pkgs, ... }:\n{ }\n",
		"{ config, lib, ... }: { }":              "{ config, lib, pkgs, ... }: { }",
		"{\n  config,\n  lib,\n  ...\n}:\n{ }\n": "{\n  config,\n  lib,\n  pkgs,\n  ...\n}:\n{ }\n",
		"{ config }: { }":                        "{ config, pkgs }: { }",
		"{ config, pkgs, ... }: { }":             "{ config, pkgs, ... }: { }",
	} {
		if got := string(EnsureArg([]byte(in), "pkgs")); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}

// TestReplaceIndented: a ”…” block replaced by a one-line value leaves no
// stray newline, and the result means the same to Nix.
func TestReplaceIndented(t *testing.T) {
	dir := t.TempDir()
	f := dir + "/configuration.nix"
	src := "{ config, ... }:\n{\n  services.foo.text = ''\n    line one\n    line two\n  '';\n  networking.hostName = \"x\";\n}\n"
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Set(f, "services.foo.text", "short")
	if err != nil {
		t.Fatal(err)
	}
	want := "{ config, ... }:\n{\n  services.foo.text = \"short\";\n  networking.hostName = \"x\";\n}\n"
	if string(p.New) != want {
		t.Errorf("got\n%s\nwant\n%s", p.New, want)
	}
	// a value that a block reads back exactly stays a block
	p, err = Set(f, "services.foo.text", "one\n  two\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p.New), "services.foo.text = ''\n    one\n      two\n  '';") {
		t.Errorf("a block that reads back exactly must stay a block:\n%s", p.New)
	}
	// every case reads back the same in Nix
	for _, v := range []string{"short", "a\nb", "  indented\n  all\n", "tab\n\tx\n", "'' and ${x}\n", "one\n  two\n",
		// the review's injection: a ' right before ${ used to become '''${, which Nix runs
		"x '${builtins.currentTime}\n", "'${x}\n'''${y}\n", "a'\n''\n", "end with '\n", "$${x}\n"} {
		p, err := Set(f, "services.foo.text", v)
		if err != nil {
			t.Fatal(err)
		}
		if got := evalAttr(t, p.New, "services.foo.text"); got != v {
			t.Errorf("%q came back as %q:\n%s", v, got, p.New)
		}
	}
}

// evalAttr reads one string from a configuration with nix-instantiate.
func evalAttr(t *testing.T, src []byte, path string) string {
	t.Helper()
	if _, err := exec.LookPath("nix-instantiate"); err != nil {
		t.Skip("no nix-instantiate")
	}
	f := t.TempDir() + "/c.nix"
	os.WriteFile(f, src, 0o644)
	out, err := exec.Command("nix-instantiate", "--eval", "--strict", "--json", "-E",
		"(import "+f+" { config = {}; }).services.foo.text").Output()
	if err != nil {
		t.Fatalf("nix: %v\n%s", err, src)
	}
	var s string
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	return s
}
