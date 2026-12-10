package ui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"gennix/internal/drift"
)

// The header says whether the running system matches the configuration
// ("saved, not on this machine yet", "new kernel at the next restart", …). The check evaluates the
// configuration without building (seconds, then cached) in the background,
// after loading, applying and deploying.

type driftMsg struct {
	gen int
	s   drift.Status
}

func (m *Model) checkDrift() tea.Cmd { return m.driftCheck(false) }

// driftCheck: fresh asks channels.nixos.org again instead of using the answer
// remembered for up to six hours (R).
func (m *Model) driftCheck(fresh bool) tea.Cmd {
	if m.a.Home || m.a.ConfigName == "" {
		return nil
	}
	m.driftGen++
	m.driftBusy = true
	gen, a := m.driftGen, m.a
	return func() tea.Msg {
		return driftMsg{gen: gen, s: a.Drift(context.Background(), fresh)}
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
				return pill("! NixOS "+strings.TrimPrefix(u.Channel, "nixos-")+" support ends "+eol.Format("2 Jan")+" · run: gennix upgrade", cPeach)
			}
			if u.Available {
				return pill("⬆ NixOS update available · run: gennix update", cNixLight)
			}
			if u.Next != "" {
				return pill("⬆ NixOS "+u.Next+" is out · run: gennix upgrade", cNixLight)
			}
		}
		return sSubtle.Render("✓ system up to date")
	case drift.Restart:
		return pill("↻ new kernel at the next restart", cNixLight)
	case drift.NextBoot:
		return pill("↻ starts at next restart", cPeach)
	case drift.Testing:
		return pill("⟳ applied until restart · A keeps", cYellow)
	case drift.Built, drift.Behind:
		return pill("⟳ saved, not on this machine yet · A applies it", cYellow)
	case drift.Other:
		return sSubtle.Render("runs " + m.drift.RunConfig)
	}
	return sSubtle.Render("? system state unknown")
}

// updateDue: when a newer NixOS is due, a heading and the command for it.
func (m Model) updateDue() (title, cmd string) {
	if m.drift == nil || m.drift.State != drift.Current || m.drift.Updates == nil {
		return "", ""
	}
	u := m.drift.Updates
	switch {
	case u.Next != "":
		return "NixOS " + u.Next + " is out: how to upgrade", "gennix upgrade"
	case u.Available:
		return "A NixOS update is available: how to update", "gennix update"
	}
	return "", ""
}
