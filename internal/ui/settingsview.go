package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"gennix/internal/settings"
	"gennix/themes"
)

// The settings screen: gennix's own preferences, managed in gennix itself.
// Safety questions, the theme, and every color of the theme (your changes
// become your own version of it, which can be reset to the built-in one).

func (m *Model) openSettings() {
	m.open(vSettings, nil, nil)
}

func (m *Model) buildSettings() {
	add := func(id string) { m.entries = append(m.entries, entry{kind: eSetting, short: id}) }
	head := func(s string) { m.entries = append(m.entries, entry{kind: eHead, chap: s}) }
	head("Safety")
	add("confirm-readable")
	head("Motion")
	add("animations")
	head("Theme")
	for _, id := range themes.List() {
		add("theme:" + id)
	}
	t, err := themes.Load(themeID)
	if err != nil {
		return
	}
	head("Colors of " + t.Name)
	for _, k := range themes.Keys {
		add("color:" + k)
	}
	if themes.Own(themeID) && themes.Builtin(themeID) {
		add("reset")
	}
}

// settingRow: the label and value of a settings row.
func (m Model) settingRow(id string) (icon, label, detail string) {
	switch {
	case id == "confirm-readable":
		icon, detail = "○", "off: only a warning"
		if m.a.ConfirmReadable {
			icon, detail = "◉", "on"
		}
		return icon, "Ask before writing text I typed (it is readable by everyone)", detail
	case id == "animations":
		icon, detail = "◉", "on"
		if m.animOff {
			icon, detail = "○", "off: everything stands still"
		}
		return icon, "Animations (the waving flag of a theme)", detail
	case strings.HasPrefix(id, "theme:"):
		tid := strings.TrimPrefix(id, "theme:")
		name := tid
		if t, err := themes.Load(tid); err == nil {
			name = t.Name
		}
		icon = "○"
		if tid == themeID {
			icon = "◉"
		}
		switch {
		case themes.Own(tid) && themes.Builtin(tid):
			detail = "your colors"
		case themes.Own(tid):
			detail = "your own theme"
		}
		return icon, name, detail
	case strings.HasPrefix(id, "color:"):
		k := strings.TrimPrefix(id, "color:")
		t, err := themes.Load(themeID)
		if err != nil {
			return "·", k, ""
		}
		c := t.Color[k]
		sw := func(hex string) string {
			return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render("██") + " " + hex
		}
		return "·", fmt.Sprintf("%-12s", k), sw(c[0]) + "  " + sw(c[1])
	case id == "reset":
		return "↺", "Back to the built-in colors of this theme", ""
	}
	return "·", id, ""
}

// colorRole says where a theme color is used.
var colorRole = map[string]string{
	"accent":      "headings, the selected row's bar, links, the focused panel's border",
	"accent-deep": "the border of the panel with the focus, the gennix logo and the chosen button",
	"mauve":       "Advanced, your own modules, the + rows",
	"green":       "what is on, installed or done well",
	"yellow":      "pending changes and warnings",
	"red":         "errors, turned-off services, plain-text secrets",
	"peach":       "versions, examples, restart notices",
	"text":        "normal text",
	"subtle":      "hints and less important text",
	"border":      "the borders of panels without focus",
	"surface":     "the background of pills and key hints",
	"selection":   "the background of the selected row and the buttons",
	"on-color":    "text on colored pills",
}

func (m *Model) settingHelp(id string) (title string, lines []string) {
	switch {
	case id == "confirm-readable":
		return "Ask before writing text I typed", []string{
			"Everything in your configuration ends up in the Nix store, which every user and program on this machine can read.",
			"On: when you type text into a setting, gennix asks you to confirm that first. Off: it only warns.",
			"An AI agent can never confirm for you while this is on.",
			"Enter turns it on or off. On the command line: gennix settings set confirm-readable on|off",
		}
	case id == "animations":
		return "Animations", []string{
			"Some themes have a small flag next to the logo that waves gently (Pride).",
			"Off: it stands still. For anyone who finds motion distracting.",
			"Enter turns it on or off. On the command line: gennix settings set animations on|off",
		}
	case strings.HasPrefix(id, "theme:"):
		return "Theme", []string{
			"Enter uses this theme: you see it at once, and gennix remembers it.",
			"ctrl+t switches to the next theme anywhere.",
			"Change its colors below; your changes are kept as your own version in ~/.config/gennix/themes.",
		}
	case strings.HasPrefix(id, "color:"):
		k := strings.TrimPrefix(id, "color:")
		return "Color: " + k, []string{
			"Used for: " + colorRole[k] + ".",
			"Two values: on a light and on a dark terminal background.",
			"Enter changes it: type one color (#7EBAE4) for both, or two (#3B6CB5 #7EBAE4).",
		}
	case id == "reset":
		return "Back to the built-in colors", []string{"Removes your own version of this theme: its colors are the built-in ones again."}
	}
	return "", nil
}

func (m *Model) activateSetting(id string) {
	switch {
	case id == "confirm-readable":
		on := !m.a.ConfirmReadable
		if err := settings.Set("confirm-readable", map[bool]string{true: "on", false: "off"}[on]); err != nil {
			m.setStatus(stErr, err.Error())
			return
		}
		m.a.ConfirmReadable = on
		m.setStatus(stOK, "Saved: ask before writing typed text is "+map[bool]string{true: "on", false: "off"}[on])
	case id == "animations":
		off := !m.animOff
		if err := settings.Set("animations", map[bool]string{true: "off", false: "on"}[off]); err != nil {
			m.setStatus(stErr, err.Error())
			return
		}
		m.animOff = off
		m.setStatus(stOK, "Saved: animations "+map[bool]string{true: "off", false: "on"}[off])
	case strings.HasPrefix(id, "theme:"):
		tid := strings.TrimPrefix(id, "theme:")
		t, err := themes.Load(tid)
		if err != nil {
			m.setStatus(stErr, err.Error())
			return
		}
		applyTheme(t)
		if err := themes.Save(tid); err != nil {
			m.setStatus(stErr, "Not saved: "+err.Error())
			return
		}
		m.setStatus(stOK, "Theme: "+t.Name)
	case strings.HasPrefix(id, "color:"):
		k := strings.TrimPrefix(id, "color:")
		t, err := themes.Load(themeID)
		if err != nil {
			m.setStatus(stErr, err.Error())
			return
		}
		c := t.Color[k]
		m.promptKind = "color:" + k
		m.editing = true
		m.input.Placeholder = "#RRGGBB, or light and dark: #RRGGBB #RRGGBB"
		m.input.SetValue(c[0] + " " + c[1])
		m.input.CursorEnd()
		m.input.Focus()
	case id == "reset":
		if err := themes.Reset(themeID); err != nil {
			m.setStatus(stErr, err.Error())
			return
		}
		if t, err := themes.Load(themeID); err == nil {
			applyTheme(t)
		}
		m.setStatus(stOK, "The built-in colors are back")
	}
	cur := m.cursor
	m.rebuild()
	m.cursor = min(cur, max(0, len(m.entries)-1))
}

// setColor is the answer to the color prompt.
func (m *Model) setColor(key, val string) {
	t, err := themes.Load(themeID)
	if err == nil {
		t, err = themes.SetColor(t, key, val)
	}
	if err != nil {
		m.setStatus(stErr, err.Error())
		return
	}
	applyTheme(t)
	m.setStatus(stOK, fmt.Sprintf("%s is now %s · saved as your version of %s", key, strings.Join(strings.Fields(val), " / "), t.Name))
	m.rebuild()
}
