package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gennix/internal/optindex"
)

// TestAuditHoles: the attacks of the security audit before the public alpha.
// A module from a path, a second system with its own root rules, Nix itself
// and versions are not for agents; module options never take text.
func TestAuditHoles(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "configuration.nix")
	os.WriteFile(cfg, []byte("{ ... }: {\n}\n"), 0o644)
	a := &App{SystemConfig: cfg, ConfigName: "test", Channel: "test", Agent: true}
	a.opts = optindex.FromOptions("test", []optindex.Option{
		{Name: "specialisation", Type: "attribute set of (submodule)"},
		{Name: "specialisation.<name>.configuration", Type: "Toplevel NixOS config"},
		{Name: "containers", Type: "attribute set of (submodule)"},
		{Name: "containers.<name>.config", Type: "Toplevel NixOS config"},
		{Name: "containers.<name>.nixpkgs", Type: "absolute path"},
		{Name: "nix.sshServe.enable", Type: "boolean", Default: "false"},
		{Name: "nix.gc.automatic", Type: "boolean", Default: "false"},
		{Name: "services.foo.listen", Type: "16 bit unsigned integer; between 0 and 65535 (both inclusive) or (submodule)"},
	})
	a.ownFor = cfg
	ctx := context.Background()
	refused := func(c Change, why string) {
		t.Helper()
		if err := a.Check(ctx, c); err == nil {
			t.Errorf("%s: %v must be refused", why, c)
		}
	}
	refused(Change{Option: "specialisation.pwn.configuration", Value: "/home/u/nixos/evil/x.nix"}, "a module from a path")
	refused(Change{Option: "containers.pwn.config", Value: "/tmp/x.nix"}, "a container module from a path")
	refused(Change{Option: "containers.pwn.nixpkgs", Value: "/home/u/nixos/evil"}, "nixpkgs from a path")
	refused(Change{Option: "specialisation.x.configuration", Value: map[string]any{"security": map[string]any{"sudo": map[string]any{"wheelNeedsPassword": false}}}}, "root rules inside a specialisation")
	refused(Change{Option: "nix.sshServe.enable", Value: true}, "nix.sshServe opens SSH")
	if _, err := a.Undo(ctx); err == nil || !strings.Contains(err.Error(), "an agent cannot go back") {
		t.Errorf("an agent cannot undo: %v", err)
	}
	if _, err := a.Restore(ctx, "abc"); err == nil {
		t.Error("an agent cannot restore a version")
	}
	// people: the same is Advanced, a port in a union still takes a number
	a.Agent = false
	refused(Change{Option: "specialisation.x.configuration", Value: map[string]any{}}, "a specialisation is Advanced")
	refused(Change{Option: "nix.sshServe.enable", Value: true}, "nix is Advanced")
	if err := a.Check(ctx, Change{Option: "nix.gc.automatic", Value: true}); err != nil {
		t.Errorf("cleaning up the store is everyday: %v", err)
	}
	if err := a.Check(ctx, Change{Option: "services.foo.listen", Value: float64(8080)}); err != nil {
		t.Errorf("a number in a number-or-submodule option: %v", err)
	}
	a.Advanced = true
	refused(Change{Option: "specialisation.pwn.configuration", Value: "/tmp/x.nix"}, "a module path, even with Advanced")
}
