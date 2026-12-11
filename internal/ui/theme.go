package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"gennix/themes"
)

// Palette: NixOS blues with soft pastel accents, readable on dark and light
// terminals.
var (
	cNixLight = lipgloss.AdaptiveColor{Light: "#3B6CB5", Dark: "#7EBAE4"}
	cNixDeep  = lipgloss.AdaptiveColor{Light: "#5277C3", Dark: "#5277C3"}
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
	cOnColor  = lipgloss.AdaptiveColor{Light: "#11111B", Dark: "#11111B"}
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
	// a line with a line break in it would end up outside the box
	var flat []string
	for _, l := range body {
		flat = append(flat, strings.Split(l, "\n")...)
	}
	body = flat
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

// codeStyle: the Chroma styles for code blocks in help texts (light, dark).
var codeStyle = [2]string{"catppuccin-latte", "catppuccin-mocha"}

// flagColors: the colors of the theme's waving flag (none: no flag).
var flagColors []string

// themeID is the theme in use.
var themeID = themes.Default

// applyTheme sets every color and style from a theme (themes/*.theme).
func applyTheme(t themes.Theme) {
	ac := func(k string) lipgloss.AdaptiveColor {
		c := t.Color[k]
		return lipgloss.AdaptiveColor{Light: c[0], Dark: c[1]}
	}
	cNixLight, cNixDeep = ac("accent"), ac("accent-deep")
	cMauve, cGreen, cYellow, cRed, cPeach = ac("mauve"), ac("green"), ac("yellow"), ac("red"), ac("peach")
	cText, cSubtle, cBorder, cSurface, cSelBg, cOnColor = ac("text"), ac("subtle"), ac("border"), ac("surface"), ac("selection"), ac("on-color")
	codeStyle = t.Code
	flagColors = t.Flag
	themeID = t.ID
	sText = lipgloss.NewStyle().Foreground(cText)
	sSubtle = lipgloss.NewStyle().Foreground(cSubtle)
	sAccent = lipgloss.NewStyle().Foreground(cNixLight)
	sBold = lipgloss.NewStyle().Foreground(cNixLight).Bold(true)
	sMauve = lipgloss.NewStyle().Foreground(cMauve)
	sGreen = lipgloss.NewStyle().Foreground(cGreen)
	sYellow = lipgloss.NewStyle().Foreground(cYellow)
	sRed = lipgloss.NewStyle().Foreground(cRed)
	sPeach = lipgloss.NewStyle().Foreground(cPeach)
	stDim, stOK, stErr, stWarn = sSubtle, sGreen, sRed, sYellow
	catColor = []lipgloss.TerminalColor{cNixLight, cMauve, cGreen, cPeach, cYellow, cRed}
	mdMu.Lock()
	mdStyle = nil
	clear(mdCache)
	mdMu.Unlock()
}

// useChosenTheme applies the theme you chose (GENNIX_THEME or ctrl+t); a
// theme that cannot be read leaves the default and says why.
func useChosenTheme() error {
	t, err := themes.Load(themes.Chosen())
	if err != nil {
		if d, derr := themes.Load(themes.Default); derr == nil {
			applyTheme(d)
		}
		return err
	}
	applyTheme(t)
	return nil
}

// nextTheme switches to the next theme and remembers it.
func (m *Model) nextTheme() {
	ids := themes.List()
	i := 0
	for k, id := range ids {
		if id == themeID {
			i = k
		}
	}
	for n := 1; n <= len(ids); n++ {
		id := ids[(i+n)%len(ids)]
		t, err := themes.Load(id)
		if err != nil {
			m.setStatus(stErr, err.Error())
			continue
		}
		applyTheme(t)
		msg := fmt.Sprintf("Theme: %s (%d of %d) · ctrl+t for the next · your own: %s", t.Name, (i+n)%len(ids)+1, len(ids), "~/.config/gennix/themes")
		if err := themes.Save(id); err != nil {
			msg += " · not saved: " + err.Error()
		}
		m.setStatus(stOK, msg)
		return
	}
}

// waveMsg moves the flag on.
type waveMsg struct{}

func waveTick() tea.Cmd {
	return tea.Tick(180*time.Millisecond, func(time.Time) tea.Msg { return waveMsg{} })
}

// ensureWave starts the flag moving when the theme has one and animations
// are on (and it is not moving yet).
func (m *Model) ensureWave() tea.Cmd {
	if m.waving || len(flagColors) == 0 || m.animOff {
		return nil
	}
	m.waving = true
	return waveTick()
}

// flag draws the theme's flag: a short ribbon in its colors whose height
// waves gently (still when animations are off).
func (m Model) flag() string {
	if len(flagColors) == 0 {
		return ""
	}
	const cols = 12
	levels := []rune("▂▃▄▅▆▇")
	var b strings.Builder
	for x := 0; x < cols; x++ {
		h := 2.5 + 2*math.Sin(float64(m.wave)*0.5-float64(x)*0.6)
		i := max(0, min(len(levels)-1, int(math.Round(h))))
		c := flagColors[x*len(flagColors)/cols]
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(string(levels[i])))
	}
	return b.String()
}

// wrapLines wraps possibly styled text lines (which may hold line breaks) to
// w cells, keeping their spaces.
func wrapLines(lines []string, w int) []string {
	var out []string
	for _, l := range lines {
		for _, seg := range strings.Split(l, "\n") {
			if w <= 0 || lipgloss.Width(seg) <= w {
				out = append(out, seg)
				continue
			}
			out = append(out, strings.Split(ansi.Wrap(seg, w, ""), "\n")...)
		}
	}
	return out
}
