package ui

import (
	"fmt"
	"strings"

	"gennix/internal/apps"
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
		m.entries = append(m.entries, entry{kind: eHead, chap: moduleTitle(md)})
		m.entries = append(m.entries, rows...)
	}
	m.entries = append(m.entries, entry{kind: eAppAll})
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
