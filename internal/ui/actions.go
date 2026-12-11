package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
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
	label     string   // what it does, for the menu: "Save the waiting changes"
	short     string   // the word in the footer: "save"
	essential bool     // shown in the footer when it can be used
	// footer: when set, decides instead of essential whether the footer shows it
	footer func(m *Model) bool
	// lead: first in the footer (it is cut at the end when narrow)
	lead bool
	// confirm: for an action with consequences, the question that is asked
	// first (the same key again or enter confirms; any other key cancels)
	confirm func(m *Model) string
	// explain: what happens, in the details of the actions menu (for the choices
	// of one row, which have no key of their own)
	explain string
	when    func(m *Model) bool
	run     func(m *Model) tea.Cmd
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

// actions lists every command, in the order of the menu.
func (m *Model) actions() []action {
	return []action{
		{key: "enter", alt: []string{"right", "l"}, label: "Open, choose, turn on or off, or edit what is selected", short: "open", essential: true, when: func(m *Model) bool { _, ok := m.selected(); return ok },
			run: func(m *Model) tea.Cmd { return m.activate() }},
		{key: "space", alt: []string{" "}, label: "Turn the selected setting on or off, or install or remove the selected program", short: "on/off · install",
			when: func(m *Model) bool {
				e, ok := m.selected()
				return ok && (e.kind == ePkg || e.kind == eCollOffer || e.kind == eCollItem || (e.kind == eOpt || e.kind == eMine || e.kind == eSuggest) && (e.opt.Type == "boolean" || e.opt.Type == "null or boolean"))
			},
			run: func(m *Model) tea.Cmd {
				e, _ := m.selected()
				if e.kind == eCollOffer || e.kind == eCollItem {
					m.toggleColl(e)
					return nil
				}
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
		// files edited outside gennix come first: nothing else can be saved
		// (or applied) until they are a version or thrown away
		{key: "s", alt: []string{"ctrl+s"}, label: "Save the waiting changes: write them into your configuration, check the whole system and keep them as a version (the machine does not change yet). Files edited outside gennix are saved first, with a description", short: m.saveShort(), essential: true,
			when: func(m *Model) bool { return hasPending(m) || hasOutside(m) },
			run: func(m *Model) tea.Cmd {
				if hasOutside(m) {
					return m.startSaveOutside()
				}
				return m.applyPending()
			}},
		{key: "r", alt: []string{"ctrl+r"}, label: "Discard the pending changes (or, with none, your unsaved edits made outside gennix)", short: m.discardShort(), essential: true,
			when: func(m *Model) bool { return hasPending(m) || hasOutside(m) },
			confirm: func(m *Model) string {
				if hasPending(m) {
					return fmt.Sprintf("Discard all %d pending changes?", m.pendingCount())
				}
				return m.discardQuestion()
			},
			run: func(m *Model) tea.Cmd {
				if hasPending(m) {
					m.discardPending()
					return nil
				}
				return m.discardOutside()
			}},
		{key: "/", label: "Search software and settings", short: "search", essential: true, when: func(m *Model) bool { return m.ox != nil },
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
		{key: "u", label: "History: the versions of your configuration and the NixOS generations of this machine; go back from there", short: "history", essential: true,
			when: func(m *Model) bool { return hasConfig(m) && m.view != vHistory },
			run:  func(m *Model) tea.Cmd { m.openHistory(); return nil }},
		{key: "V", label: "Try this configuration in a virtual machine (nothing on this machine changes)", short: "try in VM", essential: true, when: func(m *Model) bool { return hasConfig(m) && !hasPending(m) },
			run: func(m *Model) tea.Cmd { return m.runOutside("vm") }},
		{key: "A", label: "Apply to this machine (deploy): build your saved configuration and run it, with a trial and a way back", short: "apply to machine", essential: true, when: func(m *Model) bool { return hasConfig(m) && !hasPending(m) },
			run: func(m *Model) tea.Cmd { return m.deployHere() }},
		{key: "U", label: "Update NixOS: move your configuration to the newer NixOS code (security fixes, or the next release), check it, and run it like A, with a trial and a way back. It asks before saving anything", short: m.updateShort(), essential: true, lead: true,
			when: func(m *Model) bool { return m.canUpdate() },
			run:  func(m *Model) tea.Cmd { return m.startUpgrade(m.updateMajor()) }},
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
					m.setStatus(stWarn, "Save ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your waiting changes before switching configurations")
					return nil
				}
				m.open(vStart, nil, nil)
				return nil
			}},
		{key: "R", label: "Refresh: check again for NixOS updates and whether this machine runs your configuration, and refresh the lists of settings and software (nothing on your system changes)", short: "updates?", lead: true, when: func(m *Model) bool { return m.busy == "" },
			// in the footer when nothing waits to be saved and no update is
			// known yet (then U is there instead)
			footer: func(m *Model) bool {
				k, _ := m.nixosUpdate()
				return !hasPending(m) && !hasOutside(m) && k == "" && hasConfig(m)
			},
			run: func(m *Model) tea.Cmd { return m.refreshCatalogues() }},
		{key: "K", label: "Collections: copy a named set of software and settings onto this configuration, or save one from it", short: "collections", when: func(m *Model) bool { return hasConfig(m) && !m.a.Home && m.view != vColls },
			run: func(m *Model) tea.Cmd { m.openColls(); m.cursor = m.firstRow(); return nil }},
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
			return m.try(a), true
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
func (m *Model) runOutside(sub string, args ...string) tea.Cmd {
	if hasPending(m) {
		m.setStatus(stWarn, "Save ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your waiting changes first")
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
	c := exec.Command(self, append([]string{"-c", m.a.ConfigName, sub}, args...)...)
	c.Env = append(os.Environ(), "GENNIX_FROM_TUI=1")
	return tea.ExecProcess(c, func(err error) tea.Msg { return execMsg{err} })
}

func (m *Model) quit() tea.Cmd {
	if m.busy != "" {
		m.ask("gennix is still busy: "+m.busy+" Quitting now stops it halfway; your files may keep edits that are not saved as a version (gennix save or discard sorts that out). Quit anyway?",
			[]string{"q", "ctrl+c"}, func(*Model) tea.Cmd { return tea.Quit })
		return nil
	}
	if hasPending(m) {
		m.ask(fmt.Sprintf("Quit gennix? Your %d waiting changes are not saved and will be lost. (No: stay; then s saves them.)", m.pendingCount()),
			[]string{"q", "ctrl+c"}, func(*Model) tea.Cmd { return tea.Quit })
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
	m.ask("Allow checking "+m.a.ConfigName+"? It was adopted from "+m.a.Untrusted+". Checking runs its Nix code with your permissions, so read it first (No, then I explains it).",
		nil, func(m *Model) tea.Cmd {
			return m.run("Allowed; checking it on this machine…", true, false, func(ctx context.Context) (string, error) { return m.a.Trust(ctx, m.store) })
		})
}

func (m *Model) switchHome() tea.Cmd {
	if hasPending(m) {
		m.setStatus(stWarn, "Save ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your waiting changes before switching between System and Home")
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
	m.busy, m.busyStart = "Checking for updates and refreshing the lists…", time.Now()
	a := m.a
	return tea.Batch(spinTick(), m.driftCheck(true), tea.Sequence(func() tea.Msg {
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
	}, m.syncCatalogues()))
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
	m.openChoices("Actions · what you can do here", acts)
}

// openChoices opens the actions menu with the given choices (all of the screen,
// or the few for one row, such as a version in the history).
func (m *Model) openChoices(title string, acts []action) {
	m.palette, m.paletteTitle = acts, title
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
	return m.try(a)
}

// footerHints: the keys that work here, now (from the action list).
func (m *Model) footerHints() []string {
	if m.confirmFn != nil { // a question is open: only its answer
		return []string{keyHint("←→", "choose"), keyHint("enter", "take it"), keyHint("y", "yes"), keyHint("n · esc", "no")}
	}
	if m.view == vActions && !m.typing() { // a menu: choose or go back, nothing else
		return []string{keyHint("↑↓", "move"), keyHint("enter", "choose"), keyHint("/", "filter"), keyHint("esc", "back")}
	}
	if m.panelFocus == 1 {
		return []string{keyHint("←→", "choose"), keyHint("enter", "run it"), keyHint("tab", "next panel"), keyHint("esc", "back to the list"), keyHint("?", "all actions")}
	}
	if m.typing() {
		hints := []string{keyHint("type", "search"), keyHint("↓", "to the list"), keyHint("enter", "open"), keyHint("esc", "back")}
		if hasPending(m) {
			hints = append(hints, keyHint("ctrl+s", "save"))
		}
		return append(hints, keyHint("ctrl+p", "all actions"))
	}
	var hints, lead []string
	if len(m.buttons()) > 0 {
		hints = append(hints, keyHint("tab", "to the buttons"))
	}
	for _, a := range m.actions() {
		shown := a.essential
		if a.footer != nil {
			shown = a.footer(m)
		}
		if !shown || !a.when(m) {
			continue
		}
		if a.lead {
			lead = append(lead, keyHint(a.key, a.short))
			continue
		}
		hints = append(hints, keyHint(a.key, a.short))
	}
	// a narrow footer is cut at the end: what is due comes first
	hints = append(lead, hints...)
	return append(hints, keyHint("?", "all actions"))
}

// The Changes panel has buttons for what can be done with your changes:
// apply or discard them, or undo, try in a VM and deploy. Tab moves the focus
// there; ←→ choose, enter runs. Each button is an action with its key.

func (m *Model) buttons() []action {
	want := []string{"s", "r"}
	if !hasPending(m) && !hasOutside(m) {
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
			return m.try(bs[m.btn]), true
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

// try runs an action, but first asks about one with consequences.
func (m *Model) try(a action) tea.Cmd {
	if a.confirm != nil {
		m.ask(a.confirm(m), append([]string{a.key}, a.alt...), a.run)
		return nil
	}
	return a.run(m)
}

// ask puts a question about something with consequences: the key again
// (any of keys) or enter runs it; any other key cancels.
func (m *Model) ask(question string, keys []string, run func(*Model) tea.Cmd) {
	m.confirmKeys, m.confirmFn, m.confirmQ = keys, run, question
	k := "enter"
	for _, c := range keys {
		if strings.TrimSpace(c) != "" && c != "enter" && (!m.typing() || strings.HasPrefix(c, "ctrl+")) {
			k = c + " or enter"
			break
		}
	}
	m.confirmYes, m.confirmNo = k, false
}

// popup draws the open question as a box in the middle of the screen, over
// what is there, with a Yes and a No button.
type popupGeom struct {
	x, y, w int
	body    []string
	btnY    int    // the screen line of the buttons
	yes, no [2]int // their columns: from, to (exclusive)
}

// geom lays the popup out, for drawing it and for mouse clicks.
func (m Model) geom() popupGeom {
	w := min(64, m.width-8)
	var body []string
	for _, l := range wrap(m.confirmQ, w-4) {
		body = append(body, sText.Bold(true).Render(l))
	}
	btnLine := len(body) + 1
	btn := func(text string, on bool) string {
		if on {
			return lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Background(cNixDeep).Bold(true).Render("  " + text + "  ")
		}
		return lipgloss.NewStyle().Foreground(cText).Background(cSelBg).Render("  " + text + "  ")
	}
	yes, no := btn("Yes", !m.confirmNo), btn("No", m.confirmNo)
	buttons := yes + "     " + no
	body = append(body, "", lipgloss.PlaceHorizontal(w-4, lipgloss.Center, buttons), "",
		lipgloss.PlaceHorizontal(w-4, lipgloss.Center, sSubtle.Render("click, or ←→ and enter · y yes · n or esc no")))
	g := popupGeom{x: (m.width - w) / 2, w: w, body: body}
	g.y = max(1, (m.height-len(body)-2)/2)
	g.btnY = g.y + 1 + btnLine
	left := g.x + 2 + (w-4-lipgloss.Width(buttons))/2 // border, space, centering
	g.yes = [2]int{left, left + lipgloss.Width(yes)}
	g.no = [2]int{g.yes[1] + 5, g.yes[1] + 5 + lipgloss.Width(no)}
	return g
}

func (m Model) popup(screen string) string {
	g := m.geom()
	return overlay(screen, panel("Are you sure?", g.body, g.w, len(g.body)+2, true), g.x, g.y)
}

// clickPopup answers the question when Yes or No is clicked.
func (m *Model) clickPopup(msg tea.MouseMsg) tea.Cmd {
	if m.confirmFn == nil || msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return nil
	}
	g := m.geom()
	if msg.Y != g.btnY {
		return nil
	}
	switch {
	case msg.X >= g.yes[0] && msg.X < g.yes[1]:
		cmd, _ := m.answer("y")
		return cmd
	case msg.X >= g.no[0] && msg.X < g.no[1]:
		cmd, _ := m.answer("n")
		return cmd
	}
	return nil
}

// overlay puts box over screen with its top left corner at column x, line y.
func overlay(screen, box string, x, y int) string {
	lines := strings.Split(screen, "\n")
	for i, b := range strings.Split(box, "\n") {
		if y+i >= len(lines) {
			break
		}
		bg := lines[y+i]
		left := ansi.Truncate(bg, x, "")
		if w := ansi.StringWidth(left); w < x {
			left += strings.Repeat(" ", x-w)
		}
		lines[y+i] = left + b + ansi.TruncateLeft(bg, x+ansi.StringWidth(b), "")
	}
	return strings.Join(lines, "\n")
}

// answer handles the keys while the question popup is open: ←→ or tab
// choose Yes or No, enter takes the chosen one, y (or the action's key
// again) is yes, n or esc is no. Other keys do nothing: a stray key never
// answers. It reports whether the popup took the key.
func (m *Model) answer(key string) (tea.Cmd, bool) {
	if m.confirmFn == nil {
		return nil, false
	}
	yes := false
	switch {
	case key == "left" || key == "right" || key == "tab" || key == "shift+tab" || key == "h" || key == "l":
		m.confirmNo = !m.confirmNo
		return nil, true
	case key == "enter":
		yes = !m.confirmNo
	case key == "y" || slices.Contains(m.confirmKeys, key) && key != "esc":
		yes = true
	case key == "n" || key == "esc":
	default:
		return nil, true
	}
	run := m.confirmFn
	m.confirmFn, m.confirmKeys, m.confirmNo = nil, nil, false
	if yes {
		m.status = ""
		return run(m), true
	}
	m.setStatus(stDim, "Cancelled: nothing changed")
	return nil, true
}

// startsTyping: screens that are there to type in start in the field.
func startsTyping(v view) bool { return v == vSearch || v == vPick || v == vActions }

// escape is one step back, always the same: a field with text is cleared;
// an empty field gives the focus to the list (or closes a chooser); the list
// goes to the previous screen; the first screen closes gennix (asking first
// when changes wait).
func (m *Model) escape() tea.Cmd {
	switch {
	case m.typing() && m.search.Value() != "":
		m.search.SetValue("")
		m.query, m.showAll = "", ""
		m.cursor, m.offset = 0, 0
		m.rebuild()
		return nil
	case m.typing() && (m.view == vPkgs || m.view == vSearch) && len(m.entries) > 0:
		m.focusList()
		return nil
	case len(m.stack) > 0:
		m.back()
		return nil
	}
	return m.quit()
}

// firstRow: the first row that can be chosen (not a heading).
func (m *Model) firstRow() int {
	for i, e := range m.entries {
		if e.kind != eHead && e.kind != eHistNote && e.kind != eCollNote {
			return i
		}
	}
	return 0
}

// deployHere applies the saved configuration to this machine inside gennix
// (the same steps as gennix apply): sudo's password in a hidden field, the
// trial with "keep it?", and the passwords of users added in this session.
func (m *Model) deployHere() tea.Cmd {
	if hasPending(m) {
		m.setStatus(stWarn, "Save ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your waiting changes first")
		return nil
	}
	if hasOutside(m) {
		m.setStatus(stWarn, m.outsideNote()+": save ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") them first")
		return nil
	}
	if m.a.SystemConfig == "" {
		m.setStatus(stWarn, "Pick or create a configuration first (C)")
		return nil
	}
	return m.startDeploy()
}
