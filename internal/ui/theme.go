package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Palette: NixOS blues with soft pastel accents, readable on dark and light
// terminals.
var (
	cNixLight = lipgloss.AdaptiveColor{Light: "#3B6CB5", Dark: "#7EBAE4"}
	cNixDeep  = lipgloss.Color("#5277C3")
	cMauve    = lipgloss.AdaptiveColor{Light: "#8839EF", Dark: "#CBA6F7"}
	cGreen    = lipgloss.AdaptiveColor{Light: "#40A02B", Dark: "#A6E3A1"}
	cYellow   = lipgloss.AdaptiveColor{Light: "#DF8E1D", Dark: "#F9E2AF"}
	cRed      = lipgloss.AdaptiveColor{Light: "#D20F39", Dark: "#F38BA8"}
	cPeach    = lipgloss.AdaptiveColor{Light: "#FE640B", Dark: "#FAB387"}
	cText     = lipgloss.AdaptiveColor{Light: "#4C4F69", Dark: "#CDD6F4"}
	cSubtle   = lipgloss.AdaptiveColor{Light: "#8C8FA1", Dark: "#7F849C"}
	cBorder   = lipgloss.AdaptiveColor{Light: "#BCC0CC", Dark: "#45475A"}
	cSurface  = lipgloss.AdaptiveColor{Light: "#DCE0E8", Dark: "#313244"}
	cSelBg    = lipgloss.AdaptiveColor{Light: "#CCD0DA", Dark: "#3A3F5C"}
	cOnColor  = lipgloss.Color("#11111B")
)

var (
	sText   = lipgloss.NewStyle().Foreground(cText)
	sSubtle = lipgloss.NewStyle().Foreground(cSubtle)
	sAccent = lipgloss.NewStyle().Foreground(cNixLight)
	sBold   = lipgloss.NewStyle().Foreground(cNixLight).Bold(true)
	sMauve  = lipgloss.NewStyle().Foreground(cMauve)
	sGreen  = lipgloss.NewStyle().Foreground(cGreen)
	sYellow = lipgloss.NewStyle().Foreground(cYellow)
	sRed    = lipgloss.NewStyle().Foreground(cRed)
	sPeach  = lipgloss.NewStyle().Foreground(cPeach)
)

// pill renders a small rounded-looking label with a background color.
func pill(text string, bg lipgloss.TerminalColor) string {
	return lipgloss.NewStyle().Background(bg).Foreground(cOnColor).Bold(true).Padding(0, 1).Render(text)
}

// softPill is a pill on the neutral surface color.
func softPill(text string, fg lipgloss.TerminalColor) string {
	return lipgloss.NewStyle().Background(cSurface).Foreground(fg).Padding(0, 1).Render(text)
}

// keyHint renders a key as a small key cap followed by its meaning.
func keyHint(key, what string) string {
	return lipgloss.NewStyle().Background(cSurface).Foreground(cNixLight).Bold(true).Padding(0, 1).Render(key) +
		sSubtle.Render(" "+what)
}

// panel draws a rounded box of exactly w×h cells with the title in the top
// border. Body lines are truncated (ANSI-aware) to fit.
func panel(title string, body []string, w, h int, focused bool) string {
	bc := lipgloss.NewStyle().Foreground(cBorder)
	ts := lipgloss.NewStyle().Foreground(cSubtle).Bold(true)
	if focused {
		bc = lipgloss.NewStyle().Foreground(cNixDeep)
		ts = lipgloss.NewStyle().Foreground(cNixLight).Bold(true)
	}
	inner := max(1, w-2)
	t := ""
	if title != "" {
		t = ts.Render(" " + ansi.Truncate(title, max(0, inner-4), "…") + " ")
	}
	top := bc.Render("╭─") + t + bc.Render(strings.Repeat("─", max(0, inner-1-lipgloss.Width(t)))+"╮")
	var b strings.Builder
	b.WriteString(top + "\n")
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(body) {
			line = ansi.Truncate(body[i], inner-1, "…")
		}
		b.WriteString(bc.Render("│") + " " + line + strings.Repeat(" ", max(0, inner-1-lipgloss.Width(line))) + bc.Render("│") + "\n")
	}
	b.WriteString(bc.Render("╰" + strings.Repeat("─", inner) + "╯"))
	return b.String()
}

// catIcon: a colored dot per category. Only glyphs that every common monospace
// font has, so nothing renders as an empty box.
var catIcon = map[string]string{}

const dot = "●"

var catColor = []lipgloss.TerminalColor{cNixLight, cMauve, cGreen, cPeach, cYellow, cRed}

// fitANSI truncates a possibly styled string to w cells.
func fitANSI(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

func stripANSI(s string) string { return ansi.Strip(s) }
