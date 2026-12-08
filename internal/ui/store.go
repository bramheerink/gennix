package ui

import (
	"fmt"
	"slices"

	"gennix/internal/apps"
	"gennix/internal/pkgindex"
)

// The software store: a window onto nixpkgs, not all 152,000 packages. Groups
// fold open and show the most used programs first, a page at a time;
// applications and terminal programs are kept apart. Typing searches
// everything (ranked the same way).

const (
	storeInstalled = "Installed"
	storePage      = 12 // programs shown when a group opens
	storeMore      = 25 // added by "more"
)

func (m *Model) buildStore() {
	if m.pkgOpen == nil {
		m.pkgOpen, m.pkgShown = map[string]bool{}, map[string]int{}
	}
	// what you have
	installed := append(append(slices.Clone(m.installed), m.addPkgs...), m.moduleInstalled()...)
	m.entries = append(m.entries, entry{kind: ePkgGroup, chap: storeInstalled})
	if m.pkgOpen[storeInstalled] {
		for _, n := range installed {
			p := pkgindex.Pkg{Attr: n}
			if m.ix != nil {
				p, _ = m.ix.Lookup(n)
			}
			m.entries = append(m.entries, entry{kind: ePkg, pkg: p, chap: storeInstalled})
		}
	}
	if m.ix == nil {
		return
	}
	// curated: what people set up through NixOS on a desktop and at home
	for _, c := range curatedGroups {
		m.entries = append(m.entries, entry{kind: ePkgGroup, chap: c.name})
		if !m.pkgOpen[c.name] {
			continue
		}
		order, _ := c.list()
		for _, n := range order {
			if p, ok := m.ix.Lookup(n); ok {
				m.entries = append(m.entries, entry{kind: ePkg, pkg: p, chap: c.name})
			}
		}
	}
	for _, g := range m.ix.GroupCounts() {
		if g.Apps+g.CLI == 0 {
			continue
		}
		m.entries = append(m.entries, entry{kind: ePkgGroup, chap: g.Name})
		if !m.pkgOpen[g.Name] {
			continue
		}
		m.storeSection(g.Name, "app")
		if g.CLI > 0 {
			m.entries = append(m.entries, entry{kind: ePkgCLI, chap: g.Name})
			if m.pkgOpen[g.Name+"/cli"] {
				m.storeSection(g.Name, "cli")
			}
		}
	}
}

// storeSection lists the shown part of a group's applications or terminal
// programs, and a "more" row when there are more.
func (m *Model) storeSection(group, kinds string) {
	key := group + "/" + kinds
	n := m.pkgShown[key]
	if n == 0 {
		n = storePage
	}
	page, total := m.ix.Browse(group, kinds, 0, n)
	for _, p := range page {
		m.entries = append(m.entries, entry{kind: ePkg, pkg: p, chap: key})
	}
	if total > len(page) {
		m.entries = append(m.entries, entry{kind: ePkgMore, chap: key})
	}
}

// storeTotal is how many programs a group section holds.
func (m *Model) storeTotal(key string) int {
	for _, g := range m.ix.GroupCounts() {
		if key == g.Name+"/app" {
			return g.Apps
		}
		if key == g.Name+"/cli" {
			return g.CLI
		}
	}
	return 0
}

// activateStore handles enter on the store's own rows; it reports whether it did.
func (m *Model) activateStore(e entry) bool {
	switch e.kind {
	case ePkgGroup:
		m.pkgOpen[e.chap] = !m.pkgOpen[e.chap]
	case ePkgCLI:
		m.pkgOpen[e.chap+"/cli"] = !m.pkgOpen[e.chap+"/cli"]
	case ePkgMore:
		n := m.pkgShown[e.chap]
		if n == 0 {
			n = storePage
		}
		m.pkgShown[e.chap] = n + storeMore
	default:
		return false
	}
	cursor := m.cursor
	m.rebuild()
	m.cursor = min(cursor, max(0, len(m.entries)-1))
	return true
}

var kindWords = map[string]string{
	"app": "an application with a window", "tui": "a full-screen terminal program", "cli": "a command-line tool",
	"service": "a background service", "lib": "a library (for programmers)", "base": "part of the system",
	"font": "a font", "theme": "a theme or icon set",
}

// popularity says in words how common a program is (the score is its
// percentile among NixOS programs in the public popularity numbers).
func popularity(score int) string {
	switch {
	case score >= 90:
		return "★★★★★ one of the most used"
	case score >= 70:
		return "★★★★  widely used"
	case score >= 45:
		return "★★★   common"
	case score >= 20:
		return "★★    less common"
	case score > 0:
		return "★     niche"
	}
	return "no numbers known"
}

// curatedGroups come first in the Store (internal/apps/*.txt).
var curatedGroups = []struct {
	name, note string
	list       func() ([]string, map[string]string)
}{
	{storeDesktop, "programs NixOS sets up for you: games, browsers, VPNs, containers, …", apps.Desktop},
	{storeHome, "run at home: media, photos, files, smart home, ad blocking", apps.HomeServer},
}

const (
	storeDesktop = "Desktop essentials"
	storeHome    = "Home server"
)

func curatedNote(name string) string {
	for _, c := range curatedGroups {
		if c.name == name {
			order, _ := c.list()
			return fmt.Sprintf("%d · %s", len(order), c.note)
		}
	}
	return ""
}
