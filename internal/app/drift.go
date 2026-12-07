package app

import (
	"context"
	"fmt"
	"strings"

	"gennix/internal/drift"
	"gennix/internal/workspace"
)

// Drift tells whether the running system is what this configuration builds
// now (read-only evaluation, cached; force re-evaluates).
func (a *App) Drift(ctx context.Context, force bool) drift.Status {
	if a.Home {
		return drift.Status{State: drift.Unknown, Message: "only the system configuration is compared with what runs"}
	}
	return drift.Check(ctx, a.Target(ctx), a.ConfigName, workspace.Head(a.Dir()), force)
}

// DriftText is the status for people and agents.
func (a *App) DriftText(ctx context.Context, force bool) string {
	s := a.Drift(ctx, force)
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", DriftIcon(s.State), s.Message)
	if s.Error != "" {
		fmt.Fprintf(&b, "  why: %s\n", s.Error)
	}
	row := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "  %-9s %s\n", k, v)
		}
	}
	row("running", s.Running)
	if s.Default != s.Running {
		row("default", s.Default+"  (starts at the next restart)")
	}
	if s.Booted != s.Running {
		row("booted", s.Booted)
	}
	if s.Wanted != s.Running {
		row("builds", s.Wanted+"  (what "+a.ConfigName+" builds now)")
	}
	switch s.State {
	case drift.Behind, drift.Built:
		b.WriteString("\nDeploy: gennix apply\n")
	case drift.Testing:
		b.WriteString("\nKeep it after a restart: gennix apply\n")
	case drift.Restart:
		b.WriteString("\nRestart the computer when it suits you.\n")
	}
	if s.Cached {
		b.WriteString("(from the last check; gennix status --fresh checks again)\n")
	}
	return b.String()
}

// DriftIcon is a one-character summary of a state.
func DriftIcon(state string) string {
	switch state {
	case drift.Current:
		return "✓"
	case drift.Restart, drift.NextBoot:
		return "↻"
	case drift.Testing, drift.Built, drift.Behind:
		return "⟳"
	}
	return "?"
}
