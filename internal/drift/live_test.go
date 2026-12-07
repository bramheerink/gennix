package drift

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestLive checks a channel configuration (GENNIX_DRIFT_CONFIG) against this
// machine the way nixos-rebuild evaluates it (manual: it evaluates a system).
func TestLive(t *testing.T) {
	cfg := os.Getenv("GENNIX_DRIFT_CONFIG")
	if cfg == "" {
		t.Skip("set GENNIX_DRIFT_CONFIG=<configuration.nix>")
	}
	src := Source{Kind: "channel", Expr: "(import <nixpkgs/nixos> { configuration = " + cfg + "; }).config.system.build.toplevel", Dir: filepath.Dir(cfg)}
	s := Compare(context.Background(), src, true)
	t.Logf("%+v", s)
	s2 := Compare(context.Background(), src, false)
	if !s2.Cached || s2.State != s.State {
		t.Fatalf("second check must come from the cache: %+v", s2)
	}
}
