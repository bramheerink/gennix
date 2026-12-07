package drift

import (
	"context"
	"os"
	"testing"

	"gennix/internal/nixos"
)

// TestLive checks the configuration in GENNIX_DRIFT_CONFIG against this
// machine (manual: it evaluates a whole system).
func TestLive(t *testing.T) {
	cfg := os.Getenv("GENNIX_DRIFT_CONFIG")
	if cfg == "" {
		t.Skip("set GENNIX_DRIFT_CONFIG=<configuration.nix>")
	}
	s := Check(context.Background(), nixos.Target{Kind: "channel", Config: cfg}, "t480s", "", true)
	t.Logf("%+v", s)
	s2 := Check(context.Background(), nixos.Target{Kind: "channel", Config: cfg}, "t480s", "", false)
	if !s2.Cached || s2.State != s.State {
		t.Fatalf("second check must come from the cache: %+v", s2)
	}
}
