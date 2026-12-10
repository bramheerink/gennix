package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gennix/internal/optindex"
)

// TestReadableConfirm: typed text needs the user's confirmation, an agent can
// never give it, and paths, numbers and choices from a list need none.
func TestReadableConfirm(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "configuration.nix")
	os.WriteFile(cfg, []byte("{ ... }: {\n}\n"), 0o644)
	a := &App{SystemConfig: cfg, ConfigName: "test", Channel: "test", ConfirmReadable: true}
	a.opts = optindex.FromOptions("test", []optindex.Option{
		{Name: "users.users", Type: "attribute set of (submodule)"},
		{Name: "users.users.<name>.description", Type: "string", Default: `""`},
		{Name: "users.users.<name>.isNormalUser", Type: "boolean", Default: "false"},
		{Name: "services.foo.dataDir", Type: "absolute path"},
		{Name: "services.foo.port", Type: "16 bit unsigned integer; between 0 and 65535 (both inclusive)"},
		{Name: "services.foo.mode", Type: `one of "a", "b"`},
		{Name: "time.timeZone", Type: "null or string"},
	})
	a.ownFor = cfg
	ctx := context.Background()
	desc := Change{Option: "users.users.anna.description", Value: "Anna"}
	if err := a.Check(ctx, desc); !IsReadableError(err) {
		t.Fatalf("typed text without confirmation: %v", err)
	}
	if err := a.Check(ctx, Change{Option: "users.users.anna", Value: map[string]any{"isNormalUser": true, "description": "Anna"}}); !IsReadableError(err) {
		t.Errorf("typed text inside a set of settings: %v", err)
	}
	desc.Confirmed = true
	if err := a.Check(ctx, desc); err != nil {
		t.Errorf("confirmed: %v", err)
	}
	for _, c := range []Change{
		{Option: "services.foo.dataDir", Value: "/var/lib/foo"},
		{Option: "services.foo.port", Value: float64(8080)},
		{Option: "services.foo.mode", Value: "a"},
		{Option: "time.timeZone", Value: "Europe/Amsterdam"},
		{Option: "users.users.anna.description", Value: ""},
	} {
		if err := a.Check(ctx, c); err != nil {
			t.Errorf("%v needs no confirmation: %v", c, err)
		}
	}
	a.ReadableOK = true
	if err := a.Check(ctx, Change{Option: "users.users.anna.description", Value: "Anna"}); err != nil {
		t.Errorf("confirmed for the command: %v", err)
	}
	a.Agent = true
	if err := a.Check(ctx, Change{Option: "users.users.anna.description", Value: "Anna"}); err == nil || !strings.Contains(err.Error(), "an agent cannot") {
		t.Errorf("an agent cannot confirm for the user: %v", err)
	}
	a.ConfirmReadable = false
	if err := a.Check(ctx, Change{Option: "users.users.anna.description", Value: "Anna"}); err != nil {
		t.Errorf("asking turned off: %v", err)
	}
}

func TestPublicKeysNeedNoConfirm(t *testing.T) {
	o := "users.users.alice.openssh.authorizedKeys.keys"
	if !publicKeys(o, []any{"ssh-ed25519 AAAAC3Nza alice@laptop", "ecdsa-sha2-nistp256 AAAAE2 x"}) {
		t.Error("public keys should need no confirmation")
	}
	for _, v := range []any{
		[]any{"-----BEGIN OPENSSH PRIVATE KEY----- b3BlbnNzaC1rZXk"},
		[]any{"ssh-ed25519 AAAA", "hunter2"},
		"ssh-ed25519 AAAA x",
	} {
		if publicKeys(o, v) {
			t.Errorf("%v should still be confirmed", v)
		}
	}
	if publicKeys("services.foo.keys", []any{"ssh-ed25519 AAAA x"}) {
		t.Error("only authorizedKeys is exempt")
	}
}
