package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSyncOffline: when the channel moved on but there is no internet, the
// catalogues stay as they are and the note says why.
func TestSyncOffline(t *testing.T) {
	if _, err := os.Stat("/run/current-system"); err != nil {
		t.Skip("needs nix-instantiate")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9") // nothing listens there: offline
	t.Setenv("https_proxy", "http://127.0.0.1:9")
	nixpkgs := filepath.Join(dir, "x-nixos-26.11.999.abcdef1234567", "nixos")
	os.MkdirAll(nixpkgs, 0o755)
	cfg := filepath.Join(dir, "configuration.nix")
	os.WriteFile(cfg, []byte("{ ... }: { }\n"), 0o644)
	a := &App{SystemConfig: cfg, ConfigName: "test", Channel: "nixos-26.11", Nixpkgs: nixpkgs}
	if got := a.LocalRelease(context.Background()); got != "nixos-26.11.999.abcdef1234567" {
		t.Fatalf("local release %q", got)
	}
	changed, note := a.SyncCatalogues(context.Background())
	if changed || !strings.Contains(note, "update when online") || !strings.Contains(note, "nixos-26.11.999") {
		t.Fatalf("offline: changed=%v note=%q", changed, note)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "cache", "gennix")); len(entries) > 0 {
		t.Fatalf("nothing may be written offline: %v", entries)
	}
}
