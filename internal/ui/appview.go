package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"gennix/internal/apps"
	"gennix/internal/nixexpr"
	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
)

// The app view: one program with everything NixOS can do for it. A program
// is a package plus the NixOS modules that set it up (OpenSSH: the client
// and the server; Steam: programs.steam). It shows whether it is installed,
// whether its services run, the settings in your configuration, the
// commonly changed ones, and a search over all its settings.

func (m *Model) appIndex() *apps.Index {
	if m.ox == nil || m.ix == nil {
		return nil
	}
	return apps.Build(m.ox, m.ix)
}

// appOf: the program a package belongs to, if NixOS has modules for it.
func (m *Model) appOf(attr string) (*apps.App, bool) {
	x := m.appIndex()
	if x == nil {
		return nil, false
	}
	return x.Of(attr)
}

func (m *Model) openApp(p pkgindex.Pkg, a *apps.App) {
	m.open(vApp, nil, nil)
	m.app, m.appPkg = a, p
	m.rebuild()
}

func (m *Model) buildApp() {
	a := m.app
	if a == nil {
		return
	}
	m.entries = append(m.entries, entry{kind: ePkg, pkg: m.appPkg})
	m.entries = append(m.entries, m.appRows(a)...)
	m.entries = append(m.entries, entry{kind: eAppAll})
}

// appRows: per module a heading, its switch, what your configuration sets,
// the commonly changed settings and its most used on/off settings.
func (m *Model) appRows(a *apps.App) []entry {
	var out []entry
	x := m.appIndex()
	seen := map[string]bool{}
	// per module: a heading, its switch, what your configuration sets, the
	// commonly changed settings and its most used on/off settings
	for _, md := range a.Modules {
		var rows []entry
		add := func(name string) {
			// not containers a module extends (users.users for SSH keys)
			if seen[name] || strings.ContainsAny(name, "<*") || !strings.HasPrefix(name, md.Prefix+".") {
				return
			}
			if o, ok := m.ox.Lookup(name); ok && m.visible(o) {
				seen[name] = true
				rows = append(rows, entry{kind: eOpt, opt: o, short: strings.TrimPrefix(name, md.Prefix+".")})
			}
		}
		if md.Enable != "" {
			add(md.Enable)
		}
		for name := range m.cur {
			if b, ok := x.OfOption(name); ok && b == a {
				add(name)
			}
		}
		for _, name := range md.Options {
			if (optindex.Option{Name: name}).Explain().Written {
				add(name)
			}
		}
		var toggles []optindex.Option
		for _, name := range md.Options {
			if o, ok := m.ox.Lookup(name); ok && !seen[name] && (o.Type == "boolean" || o.Type == "null or boolean") {
				toggles = append(toggles, o)
			}
		}
		optindex.ByUsage(toggles)
		for i, o := range toggles {
			if i == 6 {
				break
			}
			add(o.Name)
		}
		if len(rows) == 0 {
			continue
		}
		title := moduleTitle(md)
		if b, ok := optindex.BlockOf(md.Prefix + ".enable"); ok && b.Whole {
			title += " · turned off in gennix (security)"
		}
		out = append(out, entry{kind: eHead, chap: title})
		out = append(out, rows...)
	}
	return out
}

// expandPkgs opens the settings of the expanded program under its row in the
// software list, instead of on a screen of its own.
func (m *Model) expandPkgs() {
	if m.expanded == "" {
		return
	}
	for i, e := range m.entries {
		if e.kind != ePkg || e.pkg.Attr != m.expanded {
			continue
		}
		a, ok := m.appOf(e.pkg.Attr)
		if !ok {
			return
		}
		rows := append([]entry{{kind: ePkg, short: "install"}}, m.appRows(a)...)
		rows = append(rows, entry{kind: eAppAll, pkg: e.pkg})
		for j := range rows {
			rows[j].nested = true
			rows[j].pkg = e.pkg
		}
		m.entries = slices.Insert(m.entries, i+1, rows...)
		return
	}
}

// moduleTitle: "services.openssh · runs in the background".
func moduleTitle(md apps.Module) string {
	switch md.Kind {
	case "service":
		return md.Prefix + " · runs in the background"
	case "program":
		return md.Prefix + " · set up for all users"
	}
	return md.Prefix
}

// appOptions: all settings of the open program (for the search).
func (m *Model) appOptions() []optindex.Option {
	var out []optindex.Option
	for _, md := range m.app.Modules {
		for _, name := range md.Options {
			if o, ok := m.ox.Lookup(name); ok && m.visible(o) {
				out = append(out, o)
			}
		}
	}
	return out
}

func (m *Model) appSettingsCount(a *apps.App) int {
	if a == nil {
		return 0
	}
	n := 0
	for _, md := range a.Modules {
		n += len(md.Options)
	}
	return n
}

// appTitle: "Steam" for steam, the package name otherwise.
func (m *Model) appTitle() string {
	if m.app == nil {
		return ""
	}
	return m.appPkg.Attr
}

// appState sums up a program: installed and/or running.
func (m *Model) appState(a *apps.App, attr string) string {
	var parts []string
	if m.isInstalled(attr) {
		parts = append(parts, "installed")
	}
	on := 0
	for _, md := range a.Modules {
		if md.Enable == "" {
			continue
		}
		if v, _ := m.effective(optindex.Option{Name: md.Enable}); strings.TrimSpace(v) == "true" {
			on++
		}
	}
	if on > 0 {
		parts = append(parts, fmt.Sprintf("%d of its NixOS modules on", on))
	}
	if len(parts) == 0 {
		return "not installed"
	}
	return strings.Join(parts, " · ")
}

// installedBy: the option that installs a package through its NixOS program
// module, when that is on (programs.firefox.enable installs firefox), after
// the pending changes. See apps.Index.InstalledBy.
func (m *Model) installedBy(attr string) string {
	x := m.appIndex()
	if x == nil {
		return ""
	}
	return x.InstalledBy(attr, m.valueAfter)
}

// valueAfter: an option's value as Nix text after the pending changes.
func (m *Model) valueAfter(opt string) string {
	if c, ok := m.optCh[opt]; ok {
		if c.Unset {
			return ""
		}
		return nixexpr.Value(c.Value)
	}
	if b, ok := m.cur[opt]; ok {
		return b.Value
	}
	return ""
}

// programEnable: the enable option of a package's program module (on or off).
func (m *Model) programEnable(attr string) string {
	a, ok := m.appOf(attr)
	if !ok || a.Package != attr {
		return ""
	}
	for _, md := range a.Modules {
		if md.Enable != "" && md.Kind == "program" {
			return md.Enable
		}
	}
	return ""
}

// moduleInstalled: packages installed by program modules that are on,
// not already in your package list.
func (m *Model) moduleInstalled() []string {
	x := m.appIndex()
	if x == nil {
		return nil
	}
	opts := slices.Collect(maps.Keys(m.cur))
	opts = append(opts, m.optOrder...)
	var out []string
	for pkg := range x.ModuleInstalled(opts, m.valueAfter) {
		if !slices.Contains(m.installed, pkg) && !slices.Contains(m.addPkgs, pkg) {
			out = append(out, pkg)
		}
	}
	slices.Sort(out)
	return out
}

// installedCount: everything installed after the pending changes.
func (m *Model) installedCount() int {
	return len(m.installed) + len(m.addPkgs) - len(m.rmPkgs) + len(m.moduleInstalled())
}

// appFor: the program an entry belongs to, with its name: the open program
// screen, or for a row opened under it in the software list, that program.
func (m *Model) appFor(e entry) (*apps.App, string) {
	if e.nested || m.pkgList() {
		a, _ := m.appOf(e.pkg.Attr)
		return a, e.pkg.Attr
	}
	return m.app, m.appTitle()
}

// pkgList: a screen whose programs open their settings in place.
func (m *Model) pkgList() bool { return m.view == vPkgs || m.view == vSearch }

// One search for software and settings: what you look for ("firewall",
// "icecast", "wifi") can be a program, a setting, or both. The group that
// fits the screen comes first (software in Software, settings elsewhere);
// the other shows its first few, with a row for the rest.

const searchPeek = 6

func (m *Model) buildMixed(softwareFirst bool, opts []optindex.Option) {
	q := m.search.Value()
	var pkgs []pkgindex.Pkg
	if m.ix != nil && q != "" {
		pkgs = m.ix.Search(q, 300)
	}
	sw := func(limit int) {
		for i, p := range pkgs {
			if limit > 0 && i == limit {
				break
			}
			m.entries = append(m.entries, entry{kind: ePkg, pkg: p})
		}
	}
	st := func(limit int) {
		for i, o := range opts {
			if limit > 0 && i == limit {
				break
			}
			m.entries = append(m.entries, entry{kind: eOpt, opt: o})
		}
	}
	type group struct {
		name string
		n    int
		add  func(int)
	}
	groups := []group{{"software", len(pkgs), sw}, {"settings", len(opts), st}}
	if !softwareFirst {
		groups[0], groups[1] = groups[1], groups[0]
	}
	both := groups[0].n > 0 && groups[1].n > 0
	for i, g := range groups {
		if g.n == 0 {
			continue
		}
		if both {
			m.entries = append(m.entries, entry{kind: eHead, chap: fmt.Sprintf("%s · %d", strings.ToUpper(g.name[:1])+g.name[1:], g.n)})
		}
		limit := 0
		if i == 1 && both && m.showAll != g.name {
			limit = searchPeek
		}
		g.add(limit)
		if limit > 0 && g.n > limit {
			m.entries = append(m.entries, entry{kind: eSearchMore, short: g.name, act: g.n - limit})
		}
	}
}
