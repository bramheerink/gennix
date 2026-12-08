package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gennix/internal/optindex"
)

// TestCheckRefusesModuleCode: values that would make NixOS import a file, or
// slip a security setting in through a whole set or a removal, are refused
// (review C1, I1).
func TestCheckRefusesModuleCode(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "configuration.nix")
	os.WriteFile(cfg, []byte("{ ... }: {\n  services.openssh.settings.PasswordAuthentication = false;\n}\n"), 0o644)
	a := &App{SystemConfig: cfg, ConfigName: "test", Channel: "test"}
	a.opts = optindex.FromOptions("test", []optindex.Option{
		{Name: "users.users", Type: "attribute set of (submodule)", Desc: "Users."},
		{Name: "users.users.<name>.isNormalUser", Type: "boolean", Default: "false"},
		{Name: "users.users.<name>.description", Type: "string", Default: `""`},
		{Name: "users.users.<name>.extraGroups", Type: "list of string", Default: "[ ]"},
		{Name: "users.users.<name>.openssh.authorizedKeys.keys", Type: "list of string", Default: "[ ]"},
		{Name: "users.groups", Type: "attribute set of (submodule)"},
		{Name: "users.groups.<name>.members", Type: "list of string", Default: "[ ]"},
		{Name: "services.openssh.settings", Type: "open submodule of attribute set of (atom (null, bool, int, float or string))"},
	})
	a.ownFor = cfg // no own options to read
	ctx := context.Background()
	for _, tc := range []struct {
		c    Change
		want string
	}{
		{Change{Option: "users.users.x", Value: "/tmp/evil.nix"}, "set of settings"},
		{Change{Option: "users.users.x", Value: map[string]any{"imports": []any{"/tmp/evil.nix"}}}, "module code"},
		{Change{Option: "users.users.m", Value: map[string]any{"isNormalUser": true, "extraGroups": []any{"wheel"}}}, "root rights"},
		{Change{Option: "users.users.m", Value: map[string]any{"openssh": map[string]any{"authorizedKeys": map[string]any{"keys": []any{"ssh-ed25519 A"}}}}}, "Advanced"},
		{Change{Option: "users.groups.wheel.members", Value: []any{"m"}}, "root rights"},
		{Change{Option: "services.openssh.settings.PasswordAuthentication", Unset: true}, "Advanced"},
		{Change{Option: "services.openssh.settings", Unset: true}, "Advanced"},
		{Change{Option: "users.users.anna", Value: map[string]any{"isNormalUser": true, "description": "Anna"}}, ""},
		{Change{Option: "users.users.anna.extraGroups", Value: []any{"audio"}}, ""},
	} {
		err := a.Check(ctx, tc.c)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%v: refused: %v", tc.c, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%v: want an error with %q, got %v", tc.c, tc.want, err)
		}
	}
	a.Advanced = true
	if err := a.Check(ctx, Change{Option: "users.users.x", Value: "/tmp/evil.nix"}); err == nil {
		t.Error("a module path is refused even with Advanced")
	}
}
