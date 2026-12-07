package nixos

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSameSystemAsNixosRebuild: gennix evaluates a channel configuration to
// exactly the system nixos-rebuild builds from it (<nixpkgs/nixos>). The
// rebuild check depends on it: otherwise every system would look outdated.
// (Without modulesLocation eval-config orders e.g. systemPackages
// differently.)
func TestSameSystemAsNixosRebuild(t *testing.T) {
	if testing.Short() {
		t.Skip("evaluates two systems")
	}
	if _, err := exec.Command("nix-instantiate", "--find-file", "nixpkgs").Output(); err != nil {
		t.Skip("no <nixpkgs> here")
	}
	dir := t.TempDir()
	cfg := filepath.Join(dir, "configuration.nix")
	os.WriteFile(cfg, []byte(`{ pkgs, ... }: {
  imports = [ ./extra.nix ];
  boot.loader.grub.enable = false;
  fileSystems."/" = { device = "/dev/vda"; fsType = "ext4"; };
  environment.systemPackages = [ pkgs.hello pkgs.jq ];
  system.stateVersion = "24.11";
}
`), 0o644)
	os.WriteFile(filepath.Join(dir, "extra.nix"), []byte("{ pkgs, ... }: { environment.systemPackages = [ pkgs.tree ]; services.openssh.enable = true; }\n"), 0o644)
	eval := func(expr string) string {
		out, err := exec.Command("nix-instantiate", "--eval", "-E", "("+expr+").config.system.build.toplevel.outPath").CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	ours := eval(Target{Kind: "channel", Config: cfg}.Expr())
	theirs := eval(`import <nixpkgs/nixos> { configuration = ` + cfg + `; }`)
	if ours != theirs {
		t.Fatalf("gennix evaluates %s, nixos-rebuild %s", ours, theirs)
	}
}
