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

// driftPill is the header's word on the running system. Newer NixOS code has
// its own pill (updatePill), so it shows whatever the state is.
func (m Model) driftPill() string {
	if m.drift == nil {
		if m.driftBusy {
			return sSubtle.Render("· comparing with the running system…")
		}
		return ""
	}
	switch m.drift.State {
	case drift.Current:
		if kind, _ := m.nixosUpdate(); kind != "" {
			return sSubtle.Render("✓ runs your configuration")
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

// nixosUpdate says whether newer NixOS code is due: "eol" (the release's
// support ends within a month or has ended), "update" (a newer revision of
// this release: security fixes) or "upgrade" (the next release is out).
func (m Model) nixosUpdate() (kind string, u *drift.Update) {
	if m.drift == nil || m.drift.Updates == nil {
		return "", nil
	}
	u = m.drift.Updates
	if eol, err := time.Parse("2006-01-02", u.EOL); err == nil && time.Now().After(eol.AddDate(0, -1, 0)) {
		return "eol", u
	}
	switch {
	case u.Available:
		return "update", u
	case u.Next != "":
		return "upgrade", u
	}
	return "", u
}

// updateMajor: U moves to the next release (gennix upgrade) rather than to
// the newest revision of this one (gennix update). Security fixes of the
// running release come first.
func (m Model) updateMajor() bool {
	_, u := m.nixosUpdate()
	return u != nil && !u.Available && u.Next != ""
}

// canUpdate: U can run now. An update must be the only change to what runs,
// so the configuration must run (a pending restart is fine) and nothing may
// wait to be saved.
func (m Model) canUpdate() bool {
	kind, _ := m.nixosUpdate()
	if kind == "" || m.a.ConfigName == "" || m.a.ConfigName == "system" || m.a.Home || m.a.Untrusted != "" || m.busy != "" || m.pendingCount() > 0 || len(m.outside) > 0 {
		return false
	}
	if kind == "eol" && !m.updateMajor() && !m.drift.Updates.Available {
		return false // nothing newer to move to yet
	}
	return m.drift.State == drift.Current || m.drift.State == drift.Restart
}

// updatePill: the header's word on newer NixOS code, in full or short (for a
// narrow window); "" when nothing is due.
func (m Model) updatePill(short bool) string {
	kind, u := m.nixosUpdate()
	if kind == "" {
		return ""
	}
	key := ""
	if m.canUpdate() {
		key = " · U"
	}
	switch kind {
	case "eol":
		eol, _ := time.Parse("2006-01-02", u.EOL)
		if short {
			return pill("! NixOS support ends"+key, cPeach)
		}
		return pill("! NixOS "+strings.TrimPrefix(u.Channel, "nixos-")+" support ends "+eol.Format("2 Jan")+key, cPeach)
	case "update":
		if short {
			return pill("⬆ update"+key, cNixLight)
		}
		return pill("⬆ NixOS update"+key, cNixLight)
	}
	if short {
		return pill("⬆ "+u.Next+key, cNixLight)
	}
	return pill("⬆ NixOS "+u.Next+" is out"+key, cNixLight)
}

// updateDue: when a newer NixOS is due, a heading and the command for it.
func (m Model) updateDue() (title, cmd string) {
	kind, u := m.nixosUpdate()
	switch {
	case kind == "":
		return "", ""
	case m.updateMajor():
		return "NixOS " + u.Next + " is out: how to upgrade", "gennix upgrade"
	case u.Available:
		return "A NixOS update is available: how to update", "gennix update"
	}
	return "", ""
}

// updateShort is U's word in the footer.
func (m Model) updateShort() string {
	if m.updateMajor() {
		return "upgrade NixOS"
	}
	return "update NixOS"
}

// driftPillShort is driftPill for a narrow window.
func (m Model) driftPillShort() string {
	if m.drift == nil {
		return m.driftPill()
	}
	switch m.drift.State {
	case drift.Current:
		return sSubtle.Render("✓")
	case drift.Restart:
		return pill("↻ restart: new kernel", cNixLight)
	case drift.NextBoot:
		return pill("↻ next restart", cPeach)
	case drift.Testing:
		return pill("⟳ until restart · A", cYellow)
	case drift.Built, drift.Behind:
		return pill("⟳ not applied · A", cYellow)
	}
	return m.driftPill()
}
