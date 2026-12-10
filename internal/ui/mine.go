package ui

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"gennix/internal/app"
	"gennix/internal/optindex"
)

// "My machine": the configuration as it is, by chapter. Every chapter of NixOS
// is there and folds open; an open chapter shows your settings in it, then
// common settings you have not set (the ones with a written explanation), then
// a way to search all of its settings. Nothing here lists 26,000 options.

const otherChap = "Other"

// maxSuggest is how many common settings an open chapter suggests.
const maxSuggest = 8

// resolve finds the catalogue option behind a setting in your file. A setting
// can be the option itself, an item of a per-item option
// (users.users.alice.isNormalUser -> users.users.<name>.isNormalUser), or a value
// below a freeform option (programs.dconf.profiles.user.databases).
func (m *Model) resolve(path string) (optindex.Option, bool) {
	if r, ok := m.resolved[path]; ok {
		return r.o, r.ok
	}
	o, ok := m.lookupOpt(path)
	if m.resolved == nil {
		m.resolved = map[string]resolvedOpt{}
	}
	m.resolved[path] = resolvedOpt{o, ok}
	return o, ok
}

type resolvedOpt struct {
	o  optindex.Option
	ok bool
}

func (m *Model) lookupOpt(path string) (optindex.Option, bool) {
	if o, ok := m.ox.Lookup(path); ok {
		return o, true
	}
	return m.ox.LookupParent(path)
}

// skipMine leaves out what has its own place (software) or is not a setting.
func skipMine(path string) bool {
	return path == "environment.systemPackages" || path == "home.packages" || path == "imports"
}

func (m *Model) buildMine() {
	m.countMine()
	mine := map[string][]entry{}
	add := func(path string) {
		if skipMine(path) {
			return
		}
		base, ok := m.resolve(path)
		chap := otherChap
		if ok {
			chap = optindex.CategoryOf(base)
		} else {
			base = optindex.Option{Name: path}
		}
		o := base
		o.Name = path // the concrete setting, e.g. users.users.alice.isNormalUser
		mine[chap] = append(mine[chap], entry{kind: eMine, opt: o, base: base, chap: chap})
	}
	for path := range m.cur {
		add(path)
	}
	for _, path := range m.optOrder { // new settings that are not applied yet
		if _, ok := m.cur[path]; !ok {
			add(path)
		}
	}

	m.entries = append(m.entries, entry{kind: eSoftware})
	chapters := m.ox.Categories()
	names := make([]string, 0, len(chapters)+1)
	byName := map[string]*optindex.Category{}
	for _, c := range chapters {
		names, byName[c.Name] = append(names, c.Name), c
	}
	if len(mine[otherChap]) > 0 && byName[otherChap] == nil {
		names = append(names, otherChap)
	}
	// program settings belong with the software: right below it
	for i, n := range names {
		if n == programsChap && i > 0 {
			names = append([]string{n}, append(names[:i:i], names[i+1:]...)...)
			break
		}
	}
	chapter := func(name, indent string) {
		m.entries = append(m.entries, entry{kind: eChap, chap: name, cat: byName[name], short: indent})
		if !m.openChap[name] {
			return
		}
		if name == regionChap && !m.a.Home {
			m.entries = append(m.entries, entry{kind: eRegion, chap: name})
		}
		list := mine[name]
		sort.Slice(list, func(i, j int) bool { return list[i].opt.Name < list[j].opt.Name })
		m.entries = append(m.entries, list...)
		m.entries = append(m.entries, m.suggestions(name)...)
		for _, c := range m.collectionsIn(name) {
			m.entries = append(m.entries, entry{kind: eAddItem, chap: name, short: c.prefix})
		}
		m.entries = append(m.entries, entry{kind: eAddIn, chap: name, cat: byName[name]})
	}
	// server chapters you have nothing in wait together at the bottom
	var folded []string
	for _, name := range names {
		if serverChaps[name] && len(mine[name]) == 0 {
			folded = append(folded, name)
			continue
		}
		chapter(name, "")
	}
	if len(folded) > 0 {
		m.entries = append(m.entries, entry{kind: eChap, chap: serverFold})
		if m.openChap[serverFold] {
			for _, name := range folded {
				chapter(name, "  ")
			}
		}
	}
}

// suggestions are common settings of a chapter that are not in your
// configuration: the options with a written explanation.
func (m *Model) suggestions(chap string) []entry {
	var out []entry
	for _, name := range optindex.WrittenNames() {
		if strings.ContainsAny(name, "<*") { // per item: needs a name first
			continue
		}
		o, ok := m.ox.Lookup(name)
		if !ok || optindex.CategoryOf(o) != chap || !m.visible(o) || m.has(name) {
			continue
		}
		if _, pending := m.optCh[name]; pending {
			continue // shown above, with your settings
		}
		out = append(out, entry{kind: eSuggest, opt: o, base: o, chap: chap})
		if len(out) == maxSuggest {
			break
		}
	}
	return out
}

// mineCounts returns, per chapter, how many settings are in your file and how
// many changes are pending. Computed once per rebuild: drawing a row must not
// look anything up.
func (m *Model) mineCounts() (set, pend map[string]int) {
	return m.mineSet, m.minePend
}

func (m *Model) countMine() {
	set, pend := map[string]int{}, map[string]int{}
	chapOf := func(path string) string {
		if o, ok := m.resolve(path); ok {
			return optindex.CategoryOf(o)
		}
		return otherChap
	}
	for path := range m.cur {
		if !skipMine(path) {
			set[chapOf(path)]++
		}
	}
	for _, path := range m.optOrder {
		pend[chapOf(path)]++
	}
	m.mineSet, m.minePend = set, pend
}

// mineKey handles the keys that fold chapters; it reports whether it did.
func (m *Model) mineKey(key string) (tea.Cmd, bool) {
	e, ok := m.selected()
	if !ok {
		return nil, false
	}
	switch key {
	case "enter", "right", "l":
		switch e.kind {
		case eChap:
			if key == "enter" {
				m.openChap[e.chap] = !m.openChap[e.chap]
			} else {
				m.openChap[e.chap] = true
			}
			m.rebuild()
			return nil, true
		case eRegion:
			m.openRegion("")
			return nil, true
		case eAddIn:
			m.open(vSearch, e.cat, nil)
			if e.cat != nil {
				m.search.Placeholder = "search the settings of " + e.cat.Name
			}
			return nil, true
		}
	case "left", "h", "backspace":
		if e.kind == eChap {
			m.openChap[e.chap] = false
			m.rebuild()
			return nil, true
		}
		if e.chap != "" { // a setting: fold its chapter and stand on it
			m.openChap[e.chap] = false
			m.rebuild()
			for i, x := range m.entries {
				if x.kind == eChap && x.chap == e.chap {
					m.cursor = i
				}
			}
			return nil, true
		}
	case "D":
		// remove the whole block a setting belongs to (e.g. all of
		// i18n.extraLocaleSettings), back to the NixOS default
		if e.kind != eMine || !strings.Contains(e.opt.Name, ".") {
			return nil, false
		}
		parent := e.opt.Name[:strings.LastIndex(e.opt.Name, ".")]
		m.setPending(parent, &app.Change{Option: parent, Unset: true})
		m.setStatus(stWarn, "All of "+parent+" goes back to the NixOS default ("+m.cmdKey("s")+" saves, "+m.cmdKey("r")+" discards)")
		m.rebuildKeep()
		return m.schedulePreview(), true
	case "+":
		m.open(vSearch, nil, nil)
		return nil, true
	case "B":
		m.open(vCats, nil, nil)
		return nil, true
	}
	return nil, false
}

// rebuildKeep refreshes My machine after a change, keeping the cursor on the
// same setting (a suggestion that you turn on moves up to your settings).
func (m *Model) rebuildKeep() {
	if m.view != vMine {
		return
	}
	e, _ := m.selected()
	m.rebuild()
	for i, x := range m.entries {
		if (x.kind == eMine || x.kind == eSuggest) && x.opt.Name == e.opt.Name {
			m.cursor = i
			return
		}
	}
}

// searchOpts is the search result, limited to the chapter when the search was
// started from one. Without words it lists the chapter: options with a
// written explanation first.
func (m *Model) searchOpts() []optindex.Option {
	q := m.search.Value()
	if m.app != nil {
		all := m.appOptions()
		if q == "" {
			return all
		}
		in := map[string]bool{}
		for _, o := range all {
			in[o.Name] = true
		}
		var out []optindex.Option
		for _, o := range m.ox.Search(q, 5000) {
			if in[o.Name] {
				out = append(out, o)
			}
		}
		return out
	}
	if m.cat == nil {
		return m.ox.Search(q, 300)
	}
	in := func(o optindex.Option) bool { return optindex.CategoryOf(o) == m.cat.Name }
	var out []optindex.Option
	if q == "" {
		seen := map[string]bool{}
		for _, n := range optindex.WrittenNames() {
			if o, ok := m.ox.Lookup(n); ok && in(o) && !strings.ContainsAny(n, "<*") {
				out, seen[n] = append(out, o), true
			}
		}
		for _, g := range m.cat.Groups {
			for _, o := range g.Opts {
				if !seen[o.Name] && len(out) < 300 {
					out = append(out, o)
				}
			}
		}
		return out
	}
	for _, o := range m.ox.Search(q, 2000) {
		if in(o) {
			out = append(out, o)
			if len(out) == 300 {
				break
			}
		}
	}
	return out
}

// groupUsage is how much the most used option of a group is used.
func groupUsage(g *optindex.Group) float64 {
	best := 0.0
	for _, o := range g.Opts {
		if u := optindex.Usage(o.Name); u > best {
			best = u
		}
	}
	return best
}
