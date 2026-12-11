// Package ui is the bubbletea TUI. On the left you browse all NixOS options by
// category › group › option (or search them, or the software catalogue); on the
// right you see the docs of the selected item and, below that, the changes you
// have queued with a live diff. s saves them all at once: they are written in
// place, verified with a full NixOS evaluation and kept as one version; A then
// applies the configuration to this machine (inside the TUI, with a trial).
package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gennix/internal/app"
	"gennix/internal/apps"
	"gennix/internal/configs"
	"gennix/internal/drift"
	"gennix/internal/nixedit"
	"gennix/internal/nixexpr"
	"gennix/internal/nixos"
	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
	"gennix/internal/settings"
)

type view int

const (
	vCats view = iota
	vMine      // "My machine": what is in your configuration, by chapter
	vStart
	vReport
	vGroups
	vOpts
	vSearch
	vPkgs
	vPick     // choose a value from a list (enums, locales, time zones, …)
	vApp      // one program: installed, running, its settings
	vItem     // one item of a collection (a user, a mounted drive, …)
	vRegion   // language, time zone and regional formats as what you see
	vActions  // every action that can be used now, with its key (? or ctrl+p)
	vSettings // gennix's own settings: safety questions, theme, colors
	vHistory  // versions of the configuration and NixOS generations; going back from there
	vColls    // collections: named sets of software and settings to copy onto the configuration
	vCollPlan // what copying one collection does, item by item
	vCollPick // saving a collection: tick what goes in
)

type entryKind int

const (
	eSoftware entryKind = iota
	eConfig
	eInspectNew
	eNewSystem
	eNewClean
	eNewCopy
	eCat
	eGroup
	eOpt
	ePkg
	eChap       // a chapter (category) of My machine, folds open and closed
	eMine       // a setting in your configuration
	eSuggest    // a common setting of the chapter that you have not set
	eAddIn      // search all settings of the chapter
	ePkgGroup   // a group of the software store, folds open
	ePkgCLI     // the terminal programs of a store group, fold open
	ePkgMore    // show more programs of a store group
	eChoice     // a value in the picker
	eHead       // a heading in the picker (often chosen, all values)
	eRegion     // language and regional formats together (opens the profiles)
	eAppAll     // in an app: search all its settings
	eAddItem    // add an item to a collection (a user, a drive, …)
	eAspect     // a row of the region screen (clock, money, …)
	eAction     // an action in the actions menu
	eSetting    // a row of the settings screen
	eSearchMore // search: show the rest of the second group (software or settings)
	eHist       // a version or a generation on the history screen
	eHistNote   // a warning line on the history screen
	eColl       // a collection
	eCollNew    // save this configuration as a new collection
	eCollGo     // copy the collection (the top row of its plan)
	eCollOffer  // one item of a collection, compared with the configuration
	eCollItem   // saving: one item that can go into the collection
	eCollSave   // saving: the top row, asks the name
	eCollNote   // a line that cannot be chosen (not copied, and why)
)

type entry struct {
	kind   entryKind
	cfg    configs.Config
	cat    *optindex.Category
	group  *optindex.Group
	opt    optindex.Option
	pkg    pkgindex.Pkg
	chap   string          // My machine: the chapter
	base   optindex.Option // My machine: the catalogue option behind a concrete setting
	choice optindex.Choice // picker: the value
	short  string          // a shorter label (app view: the name within its module)
	nested bool            // software list: a setting shown under its program, opened in place
	act    int             // actions menu: the index in m.palette
}

type nav struct {
	view           view
	cat            *optindex.Category
	group          *optindex.Group
	app            *apps.App // vApp: the program shown
	appPkg         pkgindex.Pkg
	itemPrefix     string // vItem: users.users
	itemName       string // vItem: anna
	cursor, offset int
	query          string
	listFocus      bool // the list had the focus, not the search field
}

type (
	loadedMsg struct {
		ox  *optindex.Index
		ix  *pkgindex.Index
		err error
	}
	winsMsg struct {
		gen  int
		wins map[string]nixos.Probe
	}
	previewMsg struct {
		gen  int
		text string
		err  error
	}
	doneMsg struct {
		text   string
		err    error
		reload bool // config changed on disk
		clear  bool // pending changes were applied
	}
	execMsg struct{ err error }
	spinMsg struct{}
)

type Model struct {
	dep         *deployState // a deploy running inside the TUI (A)
	synced      bool         // the background catalogue check has been started
	syncing     bool         // the lists are being compared (or fetched) in the background
	listsBehind bool         // the lists are for another NixOS than the configuration uses
	newUsers    []string     // users added in this session: their password is asked after a deploy
	// does the running system match this configuration (checked in the background)
	drift     *drift.Status
	driftGen  int
	driftBusy bool

	a     *app.App
	store *configs.Store

	ox        *optindex.Index
	ix        *pkgindex.Index
	loadErr   error
	cur       map[string]nixsrc.Binding
	installed []string

	// queued changes
	optCh    map[string]app.Change
	optOrder []string
	addPkgs  []string
	rmPkgs   []string

	// counts of options set in the config / pending, per category and group
	catSet, catPend     map[*optindex.Category]int
	groupSet, groupPend map[*optindex.Group]int

	nav
	stack   []nav
	entries []entry

	search       textinput.Model
	input        textinput.Model
	editing      bool
	editOpt      optindex.Option
	palette      []action             // the actions menu: what could be used on the screen it was opened from
	paletteTitle string               // its title
	listFocus    bool                 // on a screen with a search field: the list has the focus (letters are commands)
	panelFocus   int                  // 1: the Changes panel and its buttons have the focus
	wave         int                  // the phase of the theme's waving flag
	showAll      string               // search: the second group shown in full ("software" or "settings")
	hist         []histRow            // the history screen's rows
	coll         collState            // the collection screens
	waving       bool                 // the flag is moving (a tick is on its way)
	animOff      bool                 // the setting animations is off: nothing moves
	btn          int                  // the chosen button there
	confirmKeys  []string             // the keys that answer yes to the open question (with enter)
	confirmFn    func(*Model) tea.Cmd // what yes runs; nil: no question is open
	confirmQ     string               // the open question
	confirmYes   string               // the key(s) that answer yes, for the question panel
	confirmNo    bool                 // the popup's No button is chosen
	expanded     string               // software list: the program whose settings are open under it
	newFrom      string               // when non-empty, the edit field asks for the name of a new configuration

	preview    string
	previewErr string
	previewGen int

	busy      string
	busyStart time.Time
	spin      int
	result    string
	resultOK  bool
	lowOff    int

	status   string
	statusSt lipgloss.Style

	// the report screen (inspect / adopt)
	reportTitle string
	reportLines []string
	reportOff   int
	reportSrc   string
	reportHost  string
	hostChoices []string
	hostCursor  int
	adopted     string
	promptKind  string   // "source", "adoptname" or "trust" while the edit field asks for one
	outside     []string // files edited outside gennix, not saved as a version (see outside.go)

	// My machine: which chapters are folded open, and (computed per rebuild)
	// the settings per chapter and the catalogue option behind each setting
	openChap map[string]bool
	// the picker: the option, its values, and whether it holds a list
	pickOpt  optindex.Option
	pickSet  app.ChoiceSet
	pickMode pickMode

	// the software store: open groups and how many programs each shows
	pkgOpen           map[string]bool
	pkgShown          map[string]int
	mineSet, minePend map[string]int
	resolved          map[string]resolvedOpt

	// Advanced settings are hidden unless switched on (key a)
	advanced bool
	// who wins, per option, for the open group (filled in the background)
	wins    map[string]nixos.Probe
	winsGen int

	width, height int
}

// status styles (see theme.go for the palette)
var (
	stDim     = sSubtle
	stOK      = sGreen
	stErr     = sRed
	stWarn    = sYellow
	spinFrame = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
)

func New(a *app.App, store *configs.Store) (Model, error) {
	s := textinput.New()
	s.Prompt = "/ "
	s.Placeholder = "type to search"
	in := textinput.New()
	in.Prompt = ""
	m := Model{a: a, store: store, search: s, input: in, optCh: map[string]app.Change{}, statusSt: stDim, openChap: map[string]bool{}, animOff: !settings.Load().Animations}
	m.view = vMine
	m.reloadConfig()
	if a.SystemConfig == "" {
		m.view = vStart
	}
	if err := useChosenTheme(); err != nil {
		m.setStatus(stErr, "Theme: "+err.Error()+" (using the default)")
	}
	m.refreshOutside()
	m.busy, m.busyStart = "Loading the option and package catalogues…", time.Now()
	return m, nil
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(loadCatalogues(&m), spinTick(), m.ensureWave())
}

func spinTick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return spinMsg{} })
}

// ---------------------------------------------------------------------------
// state helpers

func (m *Model) reloadConfig() {
	m.cur = m.a.ConfigValues()
	m.installed = m.a.Installed()
	m.recount()
	m.refreshOutside()
}

func (m *Model) recount() {
	if m.ox == nil {
		return
	}
	m.catSet, m.catPend = map[*optindex.Category]int{}, map[*optindex.Category]int{}
	m.groupSet, m.groupPend = map[*optindex.Group]int{}, map[*optindex.Group]int{}
	for _, c := range m.ox.Categories() {
		for _, g := range c.Groups {
			for _, o := range g.Opts {
				if _, ok := m.cur[o.Name]; ok {
					m.groupSet[g]++
					m.catSet[c]++
				}
				if _, ok := m.optCh[o.Name]; ok {
					m.groupPend[g]++
					m.catPend[c]++
				}
			}
		}
	}
}

func (m *Model) pendingCount() int { return len(m.optOrder) + len(m.addPkgs) + len(m.rmPkgs) }

func (m *Model) changes() []app.Change {
	var out []app.Change
	for _, k := range m.optOrder {
		out = append(out, m.optCh[k])
	}
	if len(m.addPkgs)+len(m.rmPkgs) > 0 {
		out = append(out, app.Change{AddPkgs: slices.Clone(m.addPkgs), RmPkgs: slices.Clone(m.rmPkgs)})
	}
	return out
}

func (m *Model) setPending(name string, c *app.Change) {
	if c == nil {
		delete(m.optCh, name)
		m.optOrder = slices.DeleteFunc(m.optOrder, func(k string) bool { return k == name })
	} else {
		if _, ok := m.optCh[name]; !ok {
			m.optOrder = append(m.optOrder, name)
		}
		m.optCh[name] = *c
	}
	m.result = ""
	m.recount()
}

func (m *Model) isInstalled(attr string) bool {
	if slices.Contains(m.rmPkgs, attr) {
		return false
	}
	return slices.Contains(m.installed, attr) || slices.Contains(m.addPkgs, attr) || m.installedBy(attr) != ""
}

func (m *Model) pkgPending(attr string) bool {
	return slices.Contains(m.addPkgs, attr) || slices.Contains(m.rmPkgs, attr)
}

// effective returns the value as it will be after the queued changes, and its state.
func (m *Model) effective(o optindex.Option) (val string, state string) {
	if c, ok := m.optCh[o.Name]; ok {
		if c.Unset {
			return o.Default, "pending"
		}
		return nixexpr.Value(c.Value), "pending"
	}
	if b, ok := m.cur[o.Name]; ok {
		return strings.Join(strings.Fields(b.Value), " "), "set"
	}
	return o.Default, "default"
}

func (m *Model) setStatus(st lipgloss.Style, s string) { m.status, m.statusSt = s, st }

// ---------------------------------------------------------------------------
// entries

func (m *Model) rebuild() {
	m.entries = m.entries[:0]
	if m.view == vStart {
		list, _, _ := m.store.List()
		for _, c := range list {
			m.entries = append(m.entries, entry{kind: eConfig, cfg: c})
		}
		m.entries = append(m.entries, entry{kind: eInspectNew}, entry{kind: eNewSystem}, entry{kind: eNewClean})
		if m.a.ConfigName != "" && m.a.ConfigName != "system" {
			m.entries = append(m.entries, entry{kind: eNewCopy})
		}
		m.cursor = max(0, min(m.cursor, len(m.entries)-1))
		return
	}
	if m.ox == nil {
		return
	}
	switch m.view {
	case vMine:
		m.buildMine()
	case vPick:
		m.buildPick()
	case vCats:
		m.entries = append(m.entries, entry{kind: eSoftware})
		for _, c := range m.ox.Categories() {
			m.entries = append(m.entries, entry{kind: eCat, cat: c})
		}
	case vGroups:
		// the groups people use most first (openssh before obscure services)
		groups := slices.Clone(m.cat.Groups)
		sort.SliceStable(groups, func(a, b int) bool { return groupUsage(groups[a]) > groupUsage(groups[b]) })
		for _, g := range groups {
			m.entries = append(m.entries, entry{kind: eGroup, group: g})
		}
	case vOpts:
		opts := slices.Clone(m.group.Opts)
		optindex.ByUsage(opts) // the most used first
		for _, o := range opts {
			if m.visible(o) {
				m.entries = append(m.entries, entry{kind: eOpt, opt: o})
			}
		}
	case vSearch:
		var opts []optindex.Option
		for _, o := range m.searchOpts() {
			if m.visible(o) {
				opts = append(opts, o)
			}
		}
		if m.app == nil && m.cat == nil {
			m.buildMixed(false, opts) // software too, after the settings
			m.expandPkgs()
		} else {
			for _, o := range opts {
				m.entries = append(m.entries, entry{kind: eOpt, opt: o})
			}
		}
	case vApp:
		m.buildApp()
	case vItem:
		m.buildItem()
	case vRegion:
		m.buildRegion()
	case vActions:
		m.buildActions()
	case vSettings:
		m.buildSettings()
	case vHistory:
		m.buildHistory()
	case vColls:
		m.buildColls()
	case vCollPlan:
		m.buildCollPlan()
	case vCollPick:
		m.buildCollPick()
	case vPkgs:
		if q := m.search.Value(); q != "" && m.ix != nil {
			var opts []optindex.Option
			if m.ox != nil {
				for _, o := range m.ox.Search(q, 300) {
					if m.visible(o) {
						opts = append(opts, o)
					}
				}
			}
			m.buildMixed(true, opts) // settings too, after the software
		} else {
			m.buildStore()
		}
		m.expandPkgs()
	}
	m.cursor = max(0, min(m.cursor, len(m.entries)-1))
}

func (m *Model) open(v view, cat *optindex.Category, g *optindex.Group) {
	m.nav.listFocus = m.listFocus
	m.stack = append(m.stack, m.nav)
	m.nav = nav{view: v, cat: cat, group: g}
	// the list has the focus; screens that are there to type in (search,
	// choosing a value, the actions menu) start in the field
	m.listFocus = !startsTyping(v)
	if v == vSearch || v == vPkgs || v == vPick || v == vActions {
		m.search.SetValue("")
		m.search.Placeholder = "search software and settings"
		if m.listFocus {
			m.search.Blur()
		} else {
			m.search.Focus()
		}
	} else {
		m.search.Blur()
	}
	m.rebuild()
}

// visible hides Advanced options unless Advanced is switched on.
func (m *Model) visible(o optindex.Option) bool { return m.advanced || !o.Advanced() }

// probeGroup asks NixOS, in the background, who wins for every option of the open group.
func (m *Model) probeGroup() tea.Cmd {
	if m.view != vOpts || m.group == nil || m.a.SystemConfig == "" {
		return nil
	}
	m.winsGen++
	gen, a := m.winsGen, m.a
	var names []string
	for _, o := range m.group.Opts {
		if !strings.ContainsAny(o.Name, "<*") {
			names = append(names, o.Name)
		}
	}
	return func() tea.Msg {
		w, _ := a.WhoWins(context.Background(), names)
		return winsMsg{gen, w}
	}
}

func (m *Model) back() {
	if len(m.stack) == 0 {
		return
	}
	m.nav = m.stack[len(m.stack)-1]
	m.stack = m.stack[:len(m.stack)-1]
	m.listFocus = m.nav.listFocus
	if m.searching() {
		m.search.SetValue(m.query)
		if m.listFocus {
			m.search.Blur()
		} else {
			m.search.Focus()
		}
	} else {
		m.search.Blur()
	}
	cursor, offset := m.cursor, m.offset
	m.rebuild()
	m.cursor, m.offset = min(cursor, max(0, len(m.entries)-1)), offset
}

func (m *Model) searching() bool {
	return m.view == vSearch || m.view == vPkgs || m.view == vPick || m.view == vActions
}

// ---------------------------------------------------------------------------
// Update

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	m.ensureVisible()
	return m, cmd
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	if m.handleReportMsg(msg) {
		return nil
	}
	if m.dep != nil {
		switch msg.(type) {
		case depLineMsg, depPassMsg, depAskMsg, depKeepMsg, depDoneMsg, depTickMsg, userPwDoneMsg, tea.KeyMsg:
			return m.updateDeploy(msg)
		}
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.Width = max(10, m.width-40)
	case waveMsg:
		if len(flagColors) > 0 && !m.animOff {
			m.wave++
			m.waving = true
			return waveTick()
		}
		m.waving = false
	case spinMsg:
		if m.busy != "" {
			m.spin++
			return spinTick()
		}
	case loadedMsg:
		m.busy = ""
		if msg.err != nil {
			m.loadErr = msg.err
			m.setStatus(stErr, msg.err.Error())
			return nil
		}
		m.ox, m.ix = msg.ox, msg.ix
		m.resolved = nil // a new catalogue
		m.recount()
		m.rebuild()
		m.setStatus(stDim, fmt.Sprintf("%d options, %d packages (%s, catalogues %s old) · R refreshes",
			len(m.ox.Opts), len(m.ix.Pkgs), m.ox.Channel, m.ox.Age()))
		if !m.synced {
			m.synced = true
			return tea.Batch(m.checkDrift(), m.syncCatalogues(), syncLater())
		}
		if m.drift == nil && !m.driftBusy {
			return m.checkDrift()
		}
	case syncTickMsg:
		return tea.Batch(m.syncCatalogues(), syncLater())
	case syncMsg:
		m.syncing = false
		// not changed but a note: the lists are for another NixOS than yours
		// (offline, or the download failed)
		m.listsBehind = !msg.changed && msg.note != ""
		if msg.note != "" {
			m.setStatus(stDim, msg.note)
		}
		if msg.changed {
			return loadCatalogues(m)
		}
	case driftMsg:
		m.refreshOutside() // (also edits made in an editor meanwhile)
		if msg.gen == m.driftGen {
			m.drift, m.driftBusy = &msg.s, false
		}
	case winsMsg:
		if msg.gen == m.winsGen {
			m.wins = msg.wins
		}
	case previewMsg:
		if msg.gen == m.previewGen {
			m.preview, m.previewErr = msg.text, ""
			if msg.err != nil {
				m.preview, m.previewErr = "", msg.err.Error()
			}
		}
	case doneMsg:
		m.busy = ""
		m.refreshOutside()
		m.lowOff = 0
		if msg.err != nil {
			m.result, m.resultOK = msg.err.Error(), false
		} else {
			m.result, m.resultOK = msg.text, true
			if m.view == vColls { // a collection was saved: list it
				m.coll.list, _ = m.a.Collections()
				m.rebuild()
			}
			if msg.clear {
				m.optCh, m.optOrder, m.addPkgs, m.rmPkgs = map[string]app.Change{}, nil, nil, nil
				m.preview, m.previewErr = "", ""
			}
		}
		if msg.reload {
			m.reloadConfig()
			m.rebuild()
			m.wins = nil
			return tea.Batch(m.probeGroup(), m.checkDrift())
		}
	case execMsg:
		m.reloadConfig()
		m.rebuild()
		if msg.err != nil {
			m.setStatus(stErr, msg.err.Error())
		}
		return m.checkDrift() // a deploy changes what runs
	case tea.MouseMsg:
		return m.clickPopup(msg)
	case tea.KeyMsg:
		if cmd, ok := m.answer(msg.String()); ok { // a question is open: only its answer
			return cmd
		}
		if m.editing {
			return m.updateEdit(msg)
		}
		return m.updateKeys(msg)
	}
	return nil
}

func (m *Model) updateKeys(msg tea.KeyMsg) tea.Cmd {
	if m.view == vReport {
		return m.updateReport(msg)
	}
	key := msg.String()
	if cmd, ok := m.answer(key); ok {
		return cmd
	}
	m.status = ""

	if n := m.linkKey(key); n > 0 && m.followLink(n) {
		return nil
	}

	// the Changes panel has the focus: its buttons first
	if m.panelFocus == 1 {
		if cmd, ok := m.updatePanel(key); ok {
			return cmd
		}
	}

	if m.view == vMine && m.ox != nil {
		if cmd, ok := m.mineKey(key); ok {
			return cmd
		}
	}

	// keys that work everywhere, also while typing
	switch key {
	case "ctrl+c": // asks first when something would be lost
		return m.quit()
	case "?":
		if !m.typing() {
			m.openActions()
			return nil
		}
	case "ctrl+p", "f1":
		m.openActions()
		return nil
	case "pgup":
		m.cursor = max(0, m.cursor-m.listHeight())
		return nil
	case "pgdown":
		m.cursor = min(max(0, len(m.entries)-1), m.cursor+m.listHeight())
		return nil
	case "ctrl+u":
		m.lowOff = max(0, m.lowOff-5)
		return nil
	case "ctrl+d":
		m.lowOff += 5
		return nil
	case "esc":
		return m.escape()
	case "enter":
		// in a filter (software, search) enter keeps what you typed and goes
		// to the results; in a chooser (a value, the actions menu) it chooses
		if m.typing() && (m.view == vPkgs || m.view == vSearch) {
			m.focusList()
			m.cursor = m.firstRow()
			return nil
		}
		return m.activate()
	case "ctrl+s", "ctrl+r", "ctrl+t":
		cmd, _ := m.runAction(key)
		return cmd
	}

	if m.typing() {
		switch key {
		case "down", "tab", "ctrl+n":
			if len(m.entries) > 0 {
				m.focusList()
			}
			return nil
		case "up", "ctrl+p":
			return nil
		}
		var cmd tea.Cmd
		before := m.search.Value()
		m.search, cmd = m.search.Update(msg)
		if m.search.Value() != before {
			m.query = m.search.Value()
			m.showAll = ""
			m.cursor, m.offset = 0, 0
			m.rebuild()
		}
		return cmd
	}

	// the list has the focus: moving, then the commands
	switch key {
	case "up", "k", "ctrl+p":
		if m.cursor == 0 && m.searching() {
			m.focusSearch() // above the first row: the search field
			return nil
		}
		m.cursor = max(0, m.cursor-1)
		return nil
	case "down", "j", "ctrl+n":
		m.cursor = min(max(0, len(m.entries)-1), m.cursor+1)
		return nil
	case "tab": // on to the Changes panel and its buttons
		if len(m.buttons()) > 0 {
			m.panelFocus, m.btn = 1, 0
		} else if m.searching() {
			m.focusSearch()
		}
		return nil
	case "g", "home":
		m.cursor = 0
		return nil
	case "G", "end":
		m.cursor = max(0, len(m.entries)-1)
		return nil
	}
	if m.view == vActions && key != "/" && key != "?" {
		return nil // a menu: only moving, choosing and going back
	}
	cmd, _ := m.runAction(key)
	return cmd
}

func (m *Model) selected() (entry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.entries) {
		return entry{}, false
	}
	return m.entries[m.cursor], true
}

func (m *Model) activate() tea.Cmd {
	e, ok := m.selected()
	if !ok {
		return nil
	}
	switch e.kind {
	case eConfig:
		if err := m.store.Use(e.cfg.Name); err != nil {
			m.setStatus(stErr, err.Error())
			return nil
		}
		m.switchTo(e.cfg)
	case eInspectNew:
		m.promptKind = "source"
		m.editing = true
		m.input.Placeholder = "a directory, a .nix file, or github:owner/repo"
		m.input.SetValue("")
		m.input.Focus()
	case eNewSystem, eNewClean, eNewCopy:
		m.newFrom = map[entryKind]string{eNewSystem: "system", eNewClean: "clean", eNewCopy: m.a.ConfigName}[e.kind]
		m.editing = true
		m.input.Placeholder = "e.g. laptop, desktop, experiment"
		m.input.SetValue("")
		m.input.Focus()
	case eSoftware:
		m.open(vPkgs, nil, nil)
	case eCat:
		m.open(vGroups, e.cat, nil)
	case eGroup:
		m.open(vOpts, m.cat, e.group)
		m.wins = nil
		return m.probeGroup()
	case ePkg:
		if _, ok := m.appOf(e.pkg.Attr); ok && m.pkgList() && !e.nested {
			// open (or close) its settings right under it
			if m.expanded == e.pkg.Attr {
				m.expanded = ""
			} else {
				m.expanded = e.pkg.Attr
			}
			cur := m.cursor
			m.rebuild()
			m.cursor = cur // the rows open below it
			return nil
		}
		if a, ok := m.appOf(e.pkg.Attr); ok && m.view != vApp && !e.nested {
			m.openApp(e.pkg, a)
			return nil
		}
		m.togglePkg()
		m.rebuildKeep()
		return m.schedulePreview()
	case eAddItem:
		if c, ok := collectionOf(e.short); ok {
			m.startAddItem(c)
		}
		return nil
	case eAppAll:
		a := m.app
		if e.nested {
			a, _ = m.appOf(e.pkg.Attr)
			m.appPkg = e.pkg
		}
		m.open(vSearch, nil, nil)
		m.app = a
		m.search.Placeholder = "search the settings of " + m.appTitle()
		m.rebuild()
		return nil
	case ePkgGroup, ePkgCLI, ePkgMore:
		m.activateStore(e)
	case eChoice:
		m.choose(e.choice)
		return m.schedulePreview()
	case eAspect:
		m.startRegionPick(e.short)
	case eAction:
		return m.runPalette(e.act)
	case eHist:
		return m.activateHist(e.act)
	case eColl, eCollNew, eCollGo, eCollOffer, eCollItem, eCollSave:
		return m.activateColl(e)
	case eSearchMore:
		m.showAll = e.short
		cur := m.cursor
		m.rebuild()
		m.cursor = cur
		return nil
	case eSetting:
		m.activateSetting(e.short)
		return m.ensureWave()
	case eOpt, eMine, eSuggest:
		if e.opt.Type == "boolean" || e.opt.Type == "null or boolean" {
			m.toggleBool(e.opt)
			m.rebuildKeep()
			return m.schedulePreview()
		}
		m.startEdit(e.opt)
	}
	return nil
}

// editable reports why an option cannot be edited from the TUI, if so.
func (m *Model) editable(o optindex.Option) bool {
	switch {
	case o.ReadOnly:
		m.setStatus(stErr, o.Name+" is read-only in NixOS")
	case strings.Contains(o.Name, "<") || strings.Contains(o.Name, "*"):
		m.setStatus(stWarn, "This option applies per item (e.g. per user). Set it with: gennix set "+o.Name+" <value>, filling in the name")
	case m.cur[o.Name].Kind == nixsrc.Code && m.has(o.Name) && !nixedit.PkgRef(m.cur[o.Name].Value):
		m.setStatus(stErr, o.Name+" is computed by code in your config ("+m.cur[o.Name].Detail+"); gennix cannot change it")
	default:
		return true
	}
	return false
}

func (m *Model) has(name string) bool { _, ok := m.cur[name]; return ok }

func (m *Model) toggleBool(o optindex.Option) {
	if !m.editable(o) {
		return
	}
	if o.Type != "boolean" && o.Type != "null or boolean" {
		m.setStatus(stWarn, "Not an on/off option; press enter to edit it")
		return
	}
	val, _ := m.effective(o)
	next := val != "true"
	if b, ok := optindex.BlockOf(o.Name); ok && !b.Allows(o.Name, next) {
		m.setStatus(stErr, b.Explain())
		return
	}
	inConfig := ""
	if b, ok := m.cur[o.Name]; ok {
		inConfig = strings.TrimSpace(b.Value)
	}
	switch {
	case inConfig != "" && inConfig == strconv.FormatBool(next):
		m.setPending(o.Name, nil) // back to what the config already says
	case inConfig == "" && o.Default == strconv.FormatBool(next):
		m.setPending(o.Name, nil) // back to the default
	default:
		m.setPending(o.Name, &app.Change{Option: o.Name, Value: next})
	}
}

func (m *Model) unset(o optindex.Option) {
	if !m.editable(o) {
		return
	}
	if m.has(o.Name) {
		m.setPending(o.Name, &app.Change{Option: o.Name, Unset: true})
	} else {
		m.setPending(o.Name, nil)
	}
}

func (m *Model) togglePkg() {
	e, ok := m.selected()
	if !ok || e.kind != ePkg {
		return
	}
	n := e.pkg.Attr
	// installed by its program module (programs.firefox.enable), not by your
	// list: removing it means turning the module off, and back
	if by := m.installedBy(n); by != "" && !slices.Contains(m.installed, n) && !slices.Contains(m.addPkgs, n) {
		m.setPending(by, &app.Change{Option: by, Value: false})
		m.setStatus(stWarn, n+" was installed by "+by+": that is turned off now (waiting; "+m.cmdKey("s")+" saves, space again undoes it)")
		return
	}
	if en := m.programEnable(n); en != "" {
		if c, ok := m.optCh[en]; ok && c.Value == false {
			m.setPending(en, nil)
			m.setStatus(stOK, n+" stays installed by "+en)
			return
		}
	}
	switch {
	case slices.Contains(m.addPkgs, n):
		m.addPkgs = slices.DeleteFunc(m.addPkgs, func(s string) bool { return s == n })
	case slices.Contains(m.rmPkgs, n):
		m.rmPkgs = slices.DeleteFunc(m.rmPkgs, func(s string) bool { return s == n })
	case slices.Contains(m.installed, n):
		m.rmPkgs = append(m.rmPkgs, n)
	default:
		m.addPkgs = append(m.addPkgs, n)
	}
	m.result = ""
}

func (m *Model) startEdit(o optindex.Option) {
	if !m.editable(o) {
		return
	}
	if b, ok := optindex.BlockOf(o.Name); ok {
		m.setStatus(stErr, b.Explain())
		return
	}
	if (isLocaleOption(o.Name) || o.Name == optFormats) && m.view != vRegion {
		m.openRegion(o.Name) // one screen for all of them, as what you see
		return
	}
	if set, ok := m.a.Choices(context.Background(), o); ok {
		m.startPick(o, set)
		return
	}
	m.editing, m.editOpt = true, o
	val := ""
	if c, ok := m.optCh[o.Name]; ok && !c.Unset {
		val = asInput(c.Value)
	} else if b, ok := m.cur[o.Name]; ok && b.Kind == nixsrc.Literal {
		val = literalInput(b.Value)
	}
	m.input.Placeholder = "empty = NixOS default · JSON for lists, e.g. [22, 443]"
	m.input.SetValue(val)
	m.input.CursorEnd()
	m.input.Focus()
}

// switchTo makes c the configuration the TUI works on and goes to the categories.
func (m *Model) switchTo(c configs.Config) {
	m.a.Select(c)
	m.result, m.preview, m.previewErr = "", "", ""
	m.stack = nil
	m.nav = nav{view: vMine}
	m.openChap = map[string]bool{}
	m.search.Blur()
	m.reloadConfig()
	m.rebuild()
	m.setStatus(stOK, "Working on configuration "+c.Name+" ("+c.From+")")
}

func (m *Model) createConfig(name string) {
	var c configs.Config
	var err error
	switch m.newFrom {
	case "system":
		c, err = m.store.NewFromSystem(name)
	case "clean":
		c, err = m.store.NewClean(name)
	default:
		c, err = m.store.NewFrom(name, m.newFrom)
	}
	if err != nil {
		m.setStatus(stErr, err.Error())
		return
	}
	m.switchTo(c)
}

func (m *Model) updateEdit(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.promptKind = ""
		m.editing, m.newFrom = false, ""
		m.input.Blur()
		return nil
	case "enter":
		if k := m.promptKind; k != "" {
			val := strings.TrimSpace(m.input.Value())
			m.promptKind, m.editing = "", false
			m.input.Blur()
			if k == "collname" || k == "colldesc" { // (the description may stay empty)
				return m.collPrompt(k, val)
			}
			if k == "savemsg" { // (empty: a description is made up)
				return m.saveOutside(val)
			}
			if val == "" {
				return nil
			}
			if prefix, ok := strings.CutPrefix(k, "add:"); ok {
				if c, ok := collectionOf(prefix); ok {
					m.addItem(c, val)
				}
				return m.schedulePreview()
			}
			if key, ok := strings.CutPrefix(k, "color:"); ok {
				m.setColor(key, val)
				return nil
			}
			if k == "source" {
				return m.startInspect(val, "")
			}
			if k == "trust" {
				if strings.ToLower(val) != "yes" {
					m.setStatus(stDim, "Not allowed; nothing was evaluated")
					return nil
				}
				return m.run("Allowed; checking it on this machine…", true, false, func(ctx context.Context) (string, error) { return m.a.Trust(ctx, m.store) })
			}
			return m.startAdopt(val)
		}
		if m.newFrom != "" {
			name := strings.TrimSpace(m.input.Value())
			m.editing = false
			m.input.Blur()
			if name != "" {
				m.createConfig(name)
			}
			m.newFrom = ""
			return nil
		}
		o := m.editOpt
		raw := strings.TrimSpace(m.input.Value())
		if raw == "" {
			m.editing = false
			m.input.Blur()
			m.unset(o)
			return m.schedulePreview()
		}
		var v any
		if json.Unmarshal([]byte(raw), &v) != nil {
			v = raw
		}
		if err := o.Validate(v); err != nil {
			m.setStatus(stErr, err.Error())
			return nil
		}
		confirm := m.a.ConfirmReadable && m.a.ReadableText(context.Background(), o, v)
		commit := func(m *Model) tea.Cmd {
			m.editing = false
			m.input.Blur()
			if b, ok := m.cur[o.Name]; ok && strings.TrimSpace(b.Value) == nixexpr.Value(v) {
				m.setPending(o.Name, nil)
			} else {
				m.setPending(o.Name, &app.Change{Option: o.Name, Value: v, Confirmed: confirm})
				if o.HoldsSecret() {
					m.setStatus(stWarn, "Plain-text secret: readable by every user on this machine. See the details on the right for the safer way.")
				}
			}
			return m.schedulePreview()
		}
		if confirm { // typed text is readable by everyone: asked in the popup; No goes back to typing
			m.ask("Write this text into "+o.Name+"? "+app.ReadableNote, nil, commit)
			return nil
		}
		return commit(m)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return cmd
}

// asInput renders a JSON value for the edit field (text without quotes).
func asInput(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// literalInput turns a simple Nix literal into edit-field text.
func literalInput(nixVal string) string {
	t := strings.TrimSpace(nixVal)
	if strings.HasPrefix(t, `"`) && strings.HasSuffix(t, `"`) && !strings.Contains(t[1:len(t)-1], `"`) {
		return t[1 : len(t)-1]
	}
	if _, err := strconv.ParseFloat(t, 64); err == nil {
		return t
	}
	return ""
}

func (m *Model) schedulePreview() tea.Cmd {
	m.previewGen++
	m.lowOff = 0
	if m.pendingCount() == 0 {
		m.preview, m.previewErr = "", ""
		return nil
	}
	gen, changes, a := m.previewGen, m.changes(), m.a
	return func() tea.Msg {
		s, err := a.Preview(context.Background(), changes)
		return previewMsg{gen, s, err}
	}
}

func (m *Model) applyPending() tea.Cmd {
	if m.pendingCount() == 0 {
		m.setStatus(stDim, "Nothing to save")
		return nil
	}
	if m.previewErr != "" {
		m.setStatus(stErr, "Fix the problem shown in the changes pane first")
		return nil
	}
	changes := m.changes()
	return m.run(fmt.Sprintf("Saving %d change(s) and checking the whole system…", len(changes)), true, true,
		func(ctx context.Context) (string, error) { return m.a.Apply(ctx, changes) })
}

func (m *Model) run(what string, reload, clear bool, fn func(context.Context) (string, error)) tea.Cmd {
	if m.busy != "" {
		return nil
	}
	m.busy, m.busyStart = what, time.Now()
	return tea.Batch(spinTick(), func() tea.Msg {
		s, err := fn(context.Background())
		return doneMsg{text: s, err: err, reload: reload && err == nil, clear: clear}
	})
}

func (m *Model) listHeight() int { return max(1, m.height-1-2-2-1-boolInt(m.searching())) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (m *Model) ensureVisible() {
	h := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
}

// ---------------------------------------------------------------------------
// text helpers

func fit(s string, w int) string {
	r := []rune(s)
	switch {
	case w <= 0:
		return ""
	case len(r) <= w:
		return s
	case w == 1:
		return "…"
	}
	return string(r[:w-1]) + "…"
}

func pad(s string, w int) string {
	n := len([]rune(s))
	if n >= w {
		return fit(s, w)
	}
	return s + strings.Repeat(" ", w-n)
}

// wrap breaks text into lines of at most w runes, on word boundaries.
func wrap(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			for len([]rune(word)) > w {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				out = append(out, string([]rune(word)[:w]))
				word = string([]rune(word)[w:])
			}
			switch {
			case line == "":
				line = word
			case len([]rune(line))+1+len([]rune(word)) <= w:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	return out
}

// discardPending throws away every pending change.
func (m *Model) discardPending() {
	if m.pendingCount() > 0 {
		m.optCh, m.optOrder, m.addPkgs, m.rmPkgs = map[string]app.Change{}, nil, nil, nil
		m.preview, m.previewErr = "", ""
		m.recount()
		m.setStatus(stWarn, "Discarded all pending changes")
	}
}

// cmdKey is the key to show for a command letter: where you type (searching,
// picking), a letter goes into the search, so it takes ctrl (s → ctrl+s).
func (m Model) cmdKey(k string) string {
	if m.typing() {
		return "ctrl+" + k
	}
	return k
}
