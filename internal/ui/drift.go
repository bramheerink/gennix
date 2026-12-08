package ui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"gennix/internal/drift"
)

// The header says whether the running system matches the configuration
// ("rebuild needed", "restart recommended", …). The check evaluates the
// configuration without building (seconds, then cached) in the background,
// after loading, applying and deploying.

type driftMsg struct {
	gen int
	s   drift.Status
}

func (m *Model) checkDrift() tea.Cmd {
	if m.a.Home || m.a.ConfigName == "" {
		return nil
	}
	m.driftGen++
	m.driftBusy = true
	gen, a := m.driftGen, m.a
	return func() tea.Msg {
		return driftMsg{gen: gen, s: a.Drift(context.Background(), false)}
	}
}

// driftPill is the header's word on the running system.
func (m Model) driftPill() string {
	if m.drift == nil {
		if m.driftBusy {
			return sSubtle.Render("· comparing with the running system…")
		}
		return ""
	}
	switch m.drift.State {
	case drift.Current:
		if u := m.drift.Updates; u != nil {
			if eol, err := time.Parse("2006-01-02", u.EOL); err == nil && time.Now().After(eol.AddDate(0, -1, 0)) {
				return pill("! NixOS "+strings.TrimPrefix(u.Channel, "nixos-")+" support ends "+eol.Format("2 Jan"), cPeach)
			}
			if u.Available {
				return pill("⬆ NixOS update available", cNixLight)
			}
			if u.Next != "" {
				return pill("⬆ NixOS "+u.Next+" is out", cNixLight)
			}
		}
		return sSubtle.Render("✓ system up to date")
	case drift.Restart:
		return pill("↻ restart recommended", cPeach)
	case drift.NextBoot:
		return pill("↻ starts at next restart", cPeach)
	case drift.Testing:
		return pill("⟳ applied until restart · A keeps", cYellow)
	case drift.Built, drift.Behind:
		return pill("⟳ rebuild needed · A deploys", cYellow)
	case drift.Other:
		return sSubtle.Render("runs " + m.drift.RunConfig)
	}
	return sSubtle.Render("? system state unknown")
}
