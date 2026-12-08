package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"gennix/internal/deploy"
	"gennix/internal/drift"
	"gennix/internal/nixos"
	"gennix/internal/workspace"
)

// Drift tells whether the running system is what this configuration builds
// now (read-only evaluation, cached; force re-evaluates).
func (a *App) Drift(ctx context.Context, force bool) drift.Status {
	if a.Home {
		return drift.Status{State: drift.Unknown, Message: "only the system configuration is compared with what runs"}
	}
	t, name, head := a.Target(ctx), a.ConfigName, workspace.Head(a.Dir())
	s := drift.Machine()
	if s.Running == "" {
		return drift.Unsure(s, "this machine does not run NixOS (no /run/current-system)")
	}
	if err := t.Allowed(); err != nil {
		return drift.Unsure(s, "not checked: this configuration has not been reviewed yet")
	}
	runName, runVer := deploy.ParseRevision(deploy.Revision(s.Running))
	s.RunConfig = runName
	if runName != "" && runName != name {
		s.State, s.Message = drift.Other, fmt.Sprintf("the configuration %q runs, not this one", runName)
		return s
	}
	// what a deploy would build now; a system deployed outside gennix (e.g.
	// by nixos-rebuild from /etc/nixos) is compared with the plain system
	src := drift.Source{Kind: t.Kind, Expr: t.Expr() + ".config.system.build.toplevel", Args: t.BuildArgs(), Dir: filepath.Dir(t.Config)}
	if runName != "" {
		src = a.driftSource(t, head)
	}
	var out drift.Status
	// deployed by gennix, and the files mean what they meant then (comments
	// and layout aside): it runs what they build, without evaluating
	if p, ok := a.knownDeployed(ctx, t, runVer, force); ok && p == s.Running {
		out = s
		out.Wanted, out.Cached, out.LabelOnly = p, true, runVer != head
		drift.Classify(&out)
		if out.State == drift.Current && out.LabelOnly {
			out.Message = "up to date (newer saved versions change nothing)"
		}
	} else {
		out = drift.Compare(ctx, src, force)
	}
	if t.Kind != "flake" {
		// is a newer NixOS release out than the channel? (one small request, cached)
		if p := a.nixpkgsPath(ctx); p != "" {
			if u, err := drift.ChannelUpdate(ctx, p); err == nil {
				out.Updates = u
			}
		}
	}
	out.RunConfig = runName
	// only gennix's version label differs? (saved versions that change nothing)
	if out.State == drift.Behind && runName != "" && runVer != "" && runVer != head {
		src.Expr = workspace.SystemExpr(t, deploy.RevisionFor(name, runVer))
		if same, _, err := drift.EvalCached(ctx, src, force); err == nil && same == out.Running {
			out.Wanted, out.LabelOnly = same, true
			drift.Classify(&out)
			if out.State == drift.Current {
				out.Message = "up to date (newer saved versions change nothing)"
			}
		}
	}
	return out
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
	if u := s.Updates; u != nil && u.Available {
		fmt.Fprintf(&b, "\n⬆ a newer %s release is out: sudo nix-channel --update, then deploy (gennix refreshes its catalogues by itself)\n", u.Channel)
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

// driftSource: the system a deploy of version ver builds (the expression
// workspace.Build builds, so both give the same store path).
func (a *App) driftSource(t nixos.Target, ver string) drift.Source {
	return drift.Source{Kind: t.Kind, Expr: workspace.SystemExpr(t, deploy.RevisionFor(a.ConfigName, ver)), Args: t.BuildArgs(), Dir: filepath.Dir(t.Config)}
}

// knownDeployed: the system version ver built, when a deploy recorded it and
// the inputs still mean the same (no evaluation).
func (a *App) knownDeployed(ctx context.Context, t nixos.Target, ver string, force bool) (string, bool) {
	if ver == "" || force {
		return "", false
	}
	return drift.Known(ctx, a.driftSource(t, ver))
}

// RememberBuilt records what version rev builds (a deploy just built sys), so
// the rebuild check after the deploy needs no evaluation.
func (a *App) RememberBuilt(ctx context.Context, rev, sys string) {
	if a.Home || a.SystemConfig == "" {
		return
	}
	drift.Remember(ctx, a.driftSource(a.Target(ctx), rev), sys)
}
