package ui

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Every command of the TUI is an action: one list says its key, what it
// does and when it can be used. The footer, the actions menu (?) and the
// keys themselves all come from this list, so a hint never names a key that
// does not work where you are, and everything a key does can also be chosen
// from the menu.
//
// One rule decides what a letter does: in a search field you type; in the
// list (↓ or tab from the search field) letters are these commands, the same
// on every screen.

type action struct {
	key       string   // the key shown (also what the menu lists)
	alt       []string // other keys that do the same
	label     string   // what it does, for the menu: "Apply the pending changes"
	short     string   // the word in the footer: "apply"
	essential bool     // shown in the footer when it can be used
	when      func(m *Model) bool
	run       func(m *Model) tea.Cmd
}

func (a action) has(key string) bool {
	if a.key == key {
		return true
	}
	for _, k := range a.alt {
		if k == key {
			return true
		}
	}
	return false
}

func always(*Model) bool { return true }

func hasConfig(m *Model) bool { return m.a.SystemConfig != "" }

func hasPending(m *Model) bool { return m.pendingCount() > 0 }

// selectedSetting: the cursor is on a setting that can be changed.
func selectedSetting(m *Model) bool {
	e, ok := m.selected()
	return ok && (e.kind == eOpt || e.kind == eMine || e.kind == eSuggest)
}

// actions lists every command, in the order of the menu.
func (m *Model) actions() []action {
	return []action{
		{key: "enter", alt: []string{"right", "l"}, label: "Open, choose, turn on or off, or edit what is selected", short: "open", essential: true, when: func(m *Model) bool { _, ok := m.selected(); return ok },
			run: func(m *Model) tea.Cmd { return m.activate() }},
		{key: "space", alt: []string{" "}, label: "Turn the selected setting on or off, or install or remove the selected program", short: "on/off · install",
			when: func(m *Model) bool {
				e, ok := m.selected()
				return ok && (e.kind == ePkg || (e.kind == eOpt || e.kind == eMine || e.kind == eSuggest) && (e.opt.Type == "boolean" || e.opt.Type == "null or boolean"))
			},
			run: func(m *Model) tea.Cmd {
				e, _ := m.selected()
				if e.kind == ePkg {
					m.togglePkg()
				} else {
					m.toggleBool(e.opt)
					m.rebuildKeep()
				}
				return m.schedulePreview()
			}},
		{key: "d", label: "Remove the selected setting from your configuration (back to the NixOS default)", short: "remove",
			when: func(m *Model) bool { e, ok := m.selected(); return ok && (e.kind == eOpt || e.kind == eMine) },
			run: func(m *Model) tea.Cmd {
				e, _ := m.selected()
				m.unset(e.opt)
				m.rebuildKeep()
				return m.schedulePreview()
			}},
		{key: "D", label: "Remove the whole group the selected setting belongs to", short: "remove group",
			when: func(m *Model) bool { e, ok := m.selected(); return m.view == vMine && ok && e.kind == eMine },
			run:  func(m *Model) tea.Cmd { cmd, _ := m.mineKey("D"); return cmd }},
		{key: "s", alt: []string{"ctrl+s"}, label: "Apply the pending changes: write them, check the whole system and save a version", short: "apply", essential: true, when: hasPending,
			run: func(m *Model) tea.Cmd { return m.applyPending() }},
		{key: "r", alt: []string{"ctrl+r"}, label: "Discard the pending changes", short: "discard", essential: true, when: hasPending,
			run: func(m *Model) tea.Cmd { m.discardPending(); return nil }},
		{key: "/", label: "Search: all NixOS settings, or the list on this screen", short: "search", essential: true, when: func(m *Model) bool { return m.ox != nil },
			run: func(m *Model) tea.Cmd {
				if m.searching() {
					m.focusSearch()
					return nil
				}
				m.open(vSearch, nil, nil)
				return nil
			}},
		{key: "p", label: "Software: find, install and set up programs", short: "software", essential: true, when: func(m *Model) bool { return m.view != vPkgs },
			run: func(m *Model) tea.Cmd { m.open(vPkgs, nil, nil); return nil }},
		{key: "u", label: "Undo: go back to the version before the latest one", short: "undo", when: func(m *Model) bool { return hasConfig(m) && !hasPending(m) },
			run: func(m *Model) tea.Cmd {
				return m.run("Undoing the last version and verifying…", true, false, func(ctx context.Context) (string, error) {
					return m.a.Undo(ctx)
				})
			}},
		{key: "V", label: "Try this configuration in a virtual machine (nothing on this machine changes)", short: "try in VM", essential: true, when: func(m *Model) bool { return hasConfig(m) && !hasPending(m) },
			run: func(m *Model) tea.Cmd { return m.runOutside("vm") }},
		{key: "A", label: "Deploy: build this configuration and run it on this machine, with a way back", short: "deploy", essential: true, when: func(m *Model) bool { return hasConfig(m) && !hasPending(m) },
			run: func(m *Model) tea.Cmd { return m.runOutside("apply") }},
		{key: "a", label: "Show or hide Advanced settings (boot, users, security)", short: "advanced", when: func(m *Model) bool { return m.ox != nil },
			run: func(m *Model) tea.Cmd { m.toggleAdvanced(); return nil }},
		{key: "I", label: "Explain this whole configuration in plain words", short: "explain", when: hasConfig,
			run: func(m *Model) tea.Cmd {
				if m.a.SystemConfig == "" {
					m.setStatus(stWarn, "Pick or create a configuration first (C)")
					return nil
				}
				return m.startInspect(m.a.Dir(), m.a.Host)
			}},
		{key: "i", label: "Explain the selected configuration", short: "explain it", essential: true,
			when: func(m *Model) bool { e, ok := m.selected(); return ok && e.kind == eConfig },
			run:  func(m *Model) tea.Cmd { e, _ := m.selected(); return m.startInspect(e.cfg.Dir, e.cfg.Host) }},
		{key: "T", label: "Allow checking this adopted configuration (its Nix code runs with your permissions)", short: "trust", essential: true, when: func(m *Model) bool { return m.a.Untrusted != "" },
			run: func(m *Model) tea.Cmd { m.startTrust(); return nil }},
		{key: "H", label: "Switch between the system settings and your Home Manager settings", short: "home", when: func(m *Model) bool { return m.a.HasHome() },
			run: func(m *Model) tea.Cmd { return m.switchHome() }},
		{key: "C", label: "Configurations: choose, create or look at one", short: "configs", when: func(m *Model) bool { return m.view != vStart },
			run: func(m *Model) tea.Cmd {
				if hasPending(m) {
					m.setStatus(stWarn, "Apply ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your pending changes before switching configurations")
					return nil
				}
				m.open(vStart, nil, nil)
				return nil
			}},
		{key: "R", label: "Refresh the catalogues of settings and software from channels.nixos.org", short: "refresh", when: func(m *Model) bool { return m.busy == "" },
			run: func(m *Model) tea.Cmd { return m.refreshCatalogues() }},
		{key: ",", label: "Settings: theme, colors and safety questions", short: "settings", when: func(m *Model) bool { return m.view != vSettings },
			run: func(m *Model) tea.Cmd { m.openSettings(); return nil }},
		{key: "ctrl+t", label: "Next color theme", short: "theme", when: always,
			run: func(m *Model) tea.Cmd { m.nextTheme(); return m.ensureWave() }},
		{key: "esc", alt: []string{"left", "h", "backspace"}, label: "Back to the previous screen", short: "back", essential: true, when: func(m *Model) bool { return len(m.stack) > 0 },
			run: func(m *Model) tea.Cmd { m.back(); return nil }},
		{key: "q", label: "Quit gennix", short: "quit", essential: true, when: func(m *Model) bool { return len(m.stack) == 0 },
			run: func(m *Model) tea.Cmd { return m.quit() }},
	}
}

// keyFor is the key to show for an action (s, or ctrl+s while typing).
func (m *Model) keyFor(a action) string {
	if m.typing() {
		for _, k := range append([]string{a.key}, a.alt...) {
			if strings.HasPrefix(k, "ctrl+") || k == "enter" || k == "esc" {
				return k
			}
		}
		return ""
	}
	return a.key
}

// runAction runs the first action that has the key and can be used now.
func (m *Model) runAction(key string) (tea.Cmd, bool) {
	for _, a := range m.actions() {
		if a.has(key) && a.when(m) {
			return a.run(m), true
		}
	}
	return nil, false
}

// typing: the search field of this screen has the focus (letters go there).
func (m *Model) typing() bool { return m.searching() && !m.listFocus }

func (m *Model) focusList() {
	m.listFocus = true
	m.search.Blur()
}

func (m *Model) focusSearch() {
	m.listFocus = false
	m.search.Focus()
}

// runOutside runs a gennix command that needs the terminal (sudo, questions):
// the TUI steps aside and comes back afterwards.
func (m *Model) runOutside(sub string) tea.Cmd {
	if hasPending(m) {
		m.setStatus(stWarn, "Apply ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your pending changes first")
		return nil
	}
	if m.a.SystemConfig == "" {
		m.setStatus(stWarn, "Pick or create a configuration first (C)")
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		m.setStatus(stErr, err.Error())
		return nil
	}
	c := exec.Command(self, "-c", m.a.ConfigName, sub)
	c.Env = append(os.Environ(), "GENNIX_FROM_TUI=1")
	return tea.ExecProcess(c, func(err error) tea.Msg { return execMsg{err} })
}

func (m *Model) quit() tea.Cmd {
	if hasPending(m) && !m.quitArm {
		m.quitArm = true
		m.setStatus(stWarn, "You have changes that are not applied. Press q again to quit anyway, s to apply them.")
		return nil
	}
	return tea.Quit
}

func (m *Model) toggleAdvanced() {
	m.advanced = !m.advanced
	m.a.Advanced = m.advanced
	m.rebuild()
	if m.advanced {
		m.setStatus(stWarn, "Advanced settings shown: these can make the machine unbootable or lock you out. Try changes in a VM (V) before deploying.")
	} else {
		m.setStatus(stDim, "Advanced settings hidden")
	}
}

func (m *Model) startTrust() {
	m.promptKind = "trust"
	m.editing = true
	m.input.Placeholder = "yes"
	m.input.SetValue("")
	m.input.Focus()
}

func (m *Model) switchHome() tea.Cmd {
	if hasPending(m) {
		m.setStatus(stWarn, "Apply ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your pending changes before switching between System and Home")
		return nil
	}
	m.a.SetHome(!m.a.Home)
	m.stack, m.nav, m.wins = nil, nav{view: vMine}, nil
	m.ox = nil
	m.reloadConfig()
	m.rebuild()
	m.busy, m.busyStart = "Loading the "+map[bool]string{true: "Home Manager", false: "NixOS"}[m.a.Home]+" catalogue…", time.Now()
	a := m.a
	return tea.Batch(spinTick(), func() tea.Msg {
		ox, err := a.Options(context.Background())
		if a.Home {
			ox, err = a.HomeOptions(context.Background())
		}
		ix, _ := a.Index(context.Background())
		return loadedMsg{ox: ox, ix: ix, err: err}
	})
}

func (m *Model) refreshCatalogues() tea.Cmd {
	// the model is only changed by the loadedMsg, on the UI goroutine
	m.busy, m.busyStart = "Refreshing the catalogues from channels.nixos.org…", time.Now()
	a := m.a
	return tea.Batch(spinTick(), func() tea.Msg {
		ctx := context.Background()
		if _, err := a.Refresh(ctx); err != nil {
			return loadedMsg{err: err}
		}
		ox, err := a.Options(ctx)
		if err != nil {
			return loadedMsg{err: err}
		}
		ix, err := a.Index(ctx)
		return loadedMsg{ox: ox, ix: ix, err: err}
	})
}

// openActions opens the actions menu: every action that can be used on this
// screen, now, with its key. Choosing one goes back and runs it there.
func (m *Model) openActions() {
	if m.view == vActions {
		return
	}
	var acts []action
	for _, a := range m.actions() {
		if a.when(m) {
			acts = append(acts, a)
		}
	}
	m.palette = acts
	m.open(vActions, nil, nil)
	m.search.Placeholder = "what do you want to do?"
	m.rebuild()
}

func (m *Model) buildActions() {
	q := strings.ToLower(strings.TrimSpace(m.search.Value()))
	for i, a := range m.palette {
		if q == "" || strings.Contains(strings.ToLower(a.label+" "+a.short+" "+a.key), q) {
			m.entries = append(m.entries, entry{kind: eAction, act: i})
		}
	}
}

// runPalette goes back to the screen the menu was opened from and runs the
// chosen action there.
func (m *Model) runPalette(i int) tea.Cmd {
	if i < 0 || i >= len(m.palette) {
		return nil
	}
	a := m.palette[i]
	m.back()
	if !a.when(m) {
		return nil
	}
	return a.run(m)
}

// footerHints: the keys that work here, now (from the action list).
func (m *Model) footerHints() []string {
	if m.panelFocus == 1 {
		return []string{keyHint("←→", "choose"), keyHint("enter", "run it"), keyHint("tab", "next panel"), keyHint("esc", "back to the list"), keyHint("?", "all actions")}
	}
	if m.typing() {
		hints := []string{keyHint("type", "search"), keyHint("↓", "to the list"), keyHint("enter", "open"), keyHint("esc", "back")}
		if hasPending(m) {
			hints = append(hints, keyHint("ctrl+s", "apply"))
		}
		return append(hints, keyHint("ctrl+p", "all actions"))
	}
	var hints []string
	if len(m.buttons()) > 0 {
		hints = append(hints, keyHint("tab", "to the buttons"))
	}
	for _, a := range m.actions() {
		if !a.essential || !a.when(m) {
			continue
		}
		hints = append(hints, keyHint(a.key, a.short))
	}
	return append(hints, keyHint("?", "all actions"))
}

// The Changes panel has buttons for what can be done with your changes:
// apply or discard them, or undo, try in a VM and deploy. Tab moves the focus
// there; ←→ choose, enter runs. Each button is an action with its key.

func (m *Model) buttons() []action {
	want := []string{"s", "r"}
	if !hasPending(m) {
		want = []string{"u", "V", "A"}
	}
	var out []action
	for _, k := range want {
		for _, a := range m.actions() {
			if a.key == k && a.when(m) {
				out = append(out, a)
			}
		}
	}
	return out
}

// buttonLine draws the buttons: [ apply  s ] …, the chosen one lit when the
// panel has the focus.
func (m Model) buttonLine() string {
	bs := m.buttons()
	var parts []string
	for i, a := range bs {
		k := m.keyFor(a)
		text := " " + a.short
		if k != "" {
			text += "  " + k
		}
		text += " "
		st := lipgloss.NewStyle().Foreground(cText).Background(cSelBg)
		if m.panelFocus == 1 && i == m.btn {
			st = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Background(cNixDeep).Bold(true)
		}
		parts = append(parts, st.Render(text))
	}
	return strings.Join(parts, " ")
}

// updatePanel handles the keys while the Changes panel has the focus.
func (m *Model) updatePanel(key string) (tea.Cmd, bool) {
	bs := m.buttons()
	switch key {
	case "left", "h", "up", "k", "shift+tab":
		m.btn = max(0, m.btn-1)
	case "right", "l", "down", "j":
		m.btn = min(max(0, len(bs)-1), m.btn+1)
	case "enter", " ":
		if m.btn < len(bs) {
			return bs[m.btn].run(m), true
		}
	case "tab", "esc":
		m.panelFocus = 0
		if m.searching() && key == "tab" {
			m.focusSearch()
		}
	default:
		return nil, false
	}
	return nil, true
}
