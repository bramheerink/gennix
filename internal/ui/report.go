package ui

// The report screen: "what does this configuration do for me?" (inspect),
// for your own configuration or someone else's, with adopting it as the next
// step. Everything here only reads the other configuration; adopting creates a
// new named configuration and never touches the running system.

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type (
	inspectMsg struct {
		text  string
		hosts []string // a flake with several machines: pick one first
		err   error
	}
	adoptMsg struct {
		text string
		name string
		err  error
	}
)

// startInspect reads src (a directory, a file or github:owner/repo).
func (m *Model) startInspect(src, host string) tea.Cmd {
	m.reportSrc, m.reportHost, m.hostChoices, m.adopted = src, host, nil, ""
	m.reportTitle = "What does this configuration do for me?"
	m.reportLines, m.reportOff = nil, 0
	if m.view != vReport {
		m.open(vReport, nil, nil)
	}
	a := m.a
	return m.run2("Reading "+src+" (nothing of it is run)…", func() tea.Msg {
		ctx := context.Background()
		if host == "" {
			if hosts, err := a.InspectHosts(ctx, src); err == nil && len(hosts) > 1 {
				return inspectMsg{hosts: hosts}
			}
		}
		s, err := a.Inspect(ctx, src, host)
		return inspectMsg{text: s, err: err}
	})
}

// run2 is run for commands that deliver their own message type.
func (m *Model) run2(what string, fn func() tea.Msg) tea.Cmd {
	m.busy = what
	m.busyStart = timeNow()
	return tea.Batch(spinTick(), fn)
}

func (m *Model) startAdopt(name string) tea.Cmd {
	a, store, src, host := m.a, m.store, m.reportSrc, m.reportHost
	return m.run2("Adopting it as configuration "+name+" (nothing on your system changes)…", func() tea.Msg {
		s, err := a.Adopt(context.Background(), store, src, name, host, false) // reviewing = pressing T afterwards
		return adoptMsg{text: s, name: name, err: err}
	})
}

func (m *Model) handleReportMsg(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case inspectMsg:
		m.busy = ""
		switch {
		case msg.err != nil:
			m.reportLines = append([]string{"✗ " + msg.err.Error()}, "")
		case len(msg.hosts) > 0:
			m.hostChoices = msg.hosts
			m.hostCursor = 0
			m.reportLines = []string{fmt.Sprintf("This flake configures %d machines. Pick the one to look at:", len(msg.hosts))}
		default:
			m.reportLines = strings.Split(strings.TrimRight(msg.text, "\n"), "\n")
		}
		return true
	case adoptMsg:
		m.busy = ""
		m.reportOff = 0
		if msg.err != nil {
			m.reportLines = []string{"✗ " + msg.err.Error()}
			return true
		}
		m.adopted = msg.name
		m.reportTitle = "Adopted as configuration " + msg.name
		m.reportLines = strings.Split(strings.TrimRight(msg.text, "\n"), "\n")
		return true
	}
	return false
}

func (m *Model) updateReport(msg tea.KeyMsg) tea.Cmd {
	h := m.reportHeight()
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc", "q", "left":
		m.back()
		return nil
	}
	if len(m.hostChoices) > 0 {
		switch msg.String() {
		case "up", "k":
			m.hostCursor = max(0, m.hostCursor-1)
		case "down", "j":
			m.hostCursor = min(len(m.hostChoices)-1, m.hostCursor+1)
		case "enter":
			return m.startInspect(m.reportSrc, m.hostChoices[m.hostCursor])
		}
		return nil
	}
	switch msg.String() {
	case "up", "k":
		m.reportOff = max(0, m.reportOff-1)
	case "down", "j":
		m.reportOff = min(max(0, len(m.reportLines)-h), m.reportOff+1)
	case "pgup", "ctrl+u":
		m.reportOff = max(0, m.reportOff-h)
	case "pgdown", "ctrl+d", " ":
		m.reportOff = min(max(0, len(m.reportLines)-h), m.reportOff+h)
	case "g", "home":
		m.reportOff = 0
	case "a":
		if m.adopted != "" || m.busy != "" || len(m.reportLines) == 0 || strings.HasPrefix(m.reportLines[0], "✗") {
			return nil
		}
		m.promptKind = "adoptname"
		m.editing = true
		m.input.Placeholder = "e.g. " + suggestName(m.reportSrc, m.reportHost)
		m.input.SetValue(suggestName(m.reportSrc, m.reportHost))
		m.input.CursorEnd()
		m.input.Focus()
	case "enter":
		if m.adopted != "" {
			if c, err := m.store.Get(m.adopted); err == nil {
				m.switchTo(c)
			}
		}
	}
	return nil
}

func suggestName(src, host string) string {
	if host != "" {
		return strings.ToLower(host)
	}
	n := strings.TrimSuffix(filepath.Base(strings.TrimSuffix(src, "/")), ".nix")
	n = strings.ToLower(strings.TrimSuffix(n, ".git"))
	if n == "" || n == "." || n == "configuration" || n == "nixos" {
		return "adopted"
	}
	return n
}

func (m Model) reportHeight() int { return max(3, m.height-3-2) }

// reportView draws the report full width, colored by the meaning of each line.
func (m Model) reportView() string {
	w := m.width
	inner := w - 3
	var lines []string
	if len(m.hostChoices) > 0 {
		lines = append(lines, sText.Render(m.reportLines[0]), "")
		for i, h := range m.hostChoices {
			if i == m.hostCursor {
				lines = append(lines, lipgloss.NewStyle().Foreground(cNixLight).Background(cSelBg).Bold(true).Render(pad("▌ "+h, inner)))
			} else {
				lines = append(lines, sText.Render("  "+h))
			}
		}
	} else {
		for _, l := range m.reportLines {
			for _, wl := range wrapIndent(l, inner) {
				lines = append(lines, styleReportLine(wl))
			}
		}
	}
	if m.busy != "" {
		lines = append([]string{sMauve.Render(spinFrame[m.spin%len(spinFrame)]+" ") + sText.Render(m.busy), ""}, lines...)
	}
	off := 0
	if len(m.hostChoices) == 0 {
		off = min(m.reportOff, max(0, len(lines)-m.reportHeight()))
	}
	title := m.reportTitle
	if m.reportHost != "" {
		title += " · " + m.reportHost
	}
	return lipgloss.JoinVertical(lipgloss.Left, m.header(), panel(title, lines[off:], w, m.height-3, true), m.footer())
}

// wrapIndent wraps a line and keeps its indentation on continuation lines.
func wrapIndent(l string, w int) []string {
	trimmed := strings.TrimLeft(l, " ")
	ind := strings.Repeat(" ", len(l)-len(trimmed))
	if strings.HasPrefix(trimmed, "! ") || strings.HasPrefix(trimmed, "+ ") || strings.HasPrefix(trimmed, "- ") ||
		strings.HasPrefix(trimmed, "· ") || strings.HasPrefix(trimmed, "✓ ") || strings.HasPrefix(trimmed, "✗ ") || strings.HasPrefix(trimmed, "~ ") {
		ind += "  "
	}
	parts := wrap(trimmed, max(10, w-len(ind)))
	for i := range parts {
		if i == 0 {
			parts[i] = l[:len(l)-len(trimmed)] + parts[i]
		} else {
			parts[i] = ind + parts[i]
		}
	}
	return parts
}

func styleReportLine(l string) string {
	t := strings.TrimSpace(l)
	switch {
	case t == "":
		return ""
	case !strings.HasPrefix(l, " ") && (strings.HasPrefix(t, "What it sets up") || strings.HasPrefix(t, "Software") ||
		strings.HasPrefix(t, "Users") || strings.HasPrefix(t, "Made for specific") || strings.HasPrefix(t, "Things to be careful") ||
		strings.HasPrefix(t, "Compared with") || strings.HasPrefix(t, "Created configuration") || strings.HasPrefix(t, "Checking it")):
		return sBold.Render(l)
	case strings.HasPrefix(t, "✓") || strings.HasPrefix(t, "+"):
		return sGreen.Render(l)
	case strings.HasPrefix(t, "✗") || strings.HasPrefix(t, "-"):
		return sRed.Render(l)
	case strings.HasPrefix(t, "!"):
		return sYellow.Render(l)
	case strings.HasPrefix(t, "~"):
		return sPeach.Render(l)
	case strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "   "):
		return sMauve.Render(l) // category headings
	}
	return sText.Render(l)
}

func (m Model) reportFooter() string {
	var hints []string
	switch {
	case len(m.hostChoices) > 0:
		hints = []string{keyHint("↑↓", "choose"), keyHint("enter", "look at it"), keyHint("esc", "back")}
	case m.adopted != "":
		hints = []string{keyHint("enter", "work on "+m.adopted), keyHint("↑↓", "scroll"), keyHint("esc", "back")}
	default:
		hints = []string{keyHint("↑↓", "scroll"), keyHint("a", "adopt it for this machine"), keyHint("esc", "back")}
	}
	line1 := sSubtle.Render(" Only read, never run. Adopting makes your own copy for this machine; you decide when to deploy.")
	return fit(line1, m.width) + "\n " + strings.Join(hints, "  ")
}

func timeNow() time.Time { return time.Now() }
