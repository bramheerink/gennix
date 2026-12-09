package optindex

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestFromNixpkgs: without network, the catalogue comes from the NixOS code
// itself, in the same form as the published one.
func TestFromNixpkgs(t *testing.T) {
	if testing.Short() {
		t.Skip("evaluates every NixOS option")
	}
	out, err := exec.Command("nix-instantiate", "--find-file", "nixpkgs").Output()
	if err != nil {
		t.Skip("needs nix-instantiate and <nixpkgs>")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	np, _ := filepath.EvalSymlinks(strings.TrimSpace(string(out)))
	ix, err := FromNixpkgs(context.Background(), "nixos-test", np)
	if err != nil {
		t.Fatal(err)
	}
	if len(ix.Opts) < 20000 {
		t.Errorf("only %d options", len(ix.Opts))
	}
	o, ok := ix.Lookup("services.openssh.enable")
	if !ok || o.Type != "boolean" || o.Decl != "services/networking/ssh/sshd.nix" || o.Desc == "" || o.Default != "false" {
		t.Errorf("%+v", o)
	}
	if _, ok := ix.Lookup("users.users.alice.isNormalUser"); !ok {
		t.Error("placeholders")
	}
	// cached like a download: the next start loads it
	if again, err := Load("nixos-test"); err != nil || len(again.Opts) != len(ix.Opts) {
		t.Errorf("load: %v", err)
	}
}
