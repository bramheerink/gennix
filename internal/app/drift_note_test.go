package app

import (
	"strings"
	"testing"
	"time"

	"gennix/internal/drift"
)

func TestUpdatesNote(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }
	u := &drift.Update{Channel: "nixos-26.11", Available: true, EOL: "2027-06-30"}
	n := UpdatesNote(u, day("2026-12-08"))
	if !strings.Contains(n, "gennix update") || strings.Contains(n, "security fixes only until") {
		t.Errorf("early: %q", n)
	}
	u.Available, u.Next = false, "27.05"
	n = UpdatesNote(u, day("2027-06-10"))
	if !strings.Contains(n, "NixOS 27.05 is out") || !strings.Contains(n, "only until 30 June 2027") {
		t.Errorf("late: %q", n)
	}
	if n := UpdatesNote(u, day("2027-07-02")); !strings.Contains(n, "no longer gets security fixes") {
		t.Errorf("after: %q", n)
	}
	if UpdatesNote(nil, day("2027-07-02")) != "" {
		t.Error("nil")
	}
}
