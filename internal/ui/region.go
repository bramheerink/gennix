package ui

import (
	"strings"

	"gennix/internal/app"
	"gennix/internal/optindex"
)

// Language and regional formats are nine separate NixOS settings
// (i18n.extraLocaleSettings.LC_TIME, LC_MONETARY, …) next to the language
// (i18n.defaultLocale). Few people want to pick them one by one, so the
// locale pickers start with ready-made combinations that set them together.

type regionProfile struct {
	Lang    string // i18n.defaultLocale
	Formats string // every LC_*; "" = the same as the language
	Note    string
}

var regionProfiles = []struct {
	Label string
	P     regionProfile
}{
	{"English (US) everywhere", regionProfile{"en_US.UTF-8", "", "US English; month/day dates, 12-hour clock, dollars, Letter paper, inches"}},
	{"English (US), European formats", regionProfile{"en_US.UTF-8", "en_IE.UTF-8", "English text; day/month dates, 24-hour clock, euro, A4, metric"}},
	{"English (US), ISO dates", regionProfile{"en_US.UTF-8", "en_DK.UTF-8", "English text; 2026-12-31 dates, 24-hour clock, A4, metric (money in Danish kroner)"}},
	{"English (UK) everywhere", regionProfile{"en_GB.UTF-8", "", "British English; day/month dates, pounds, A4, metric"}},
	{"English (US), Dutch formats", regionProfile{"en_US.UTF-8", "nl_NL.UTF-8", "English text; Dutch dates, euro, A4, metric"}},
	{"English (US), German formats", regionProfile{"en_US.UTF-8", "de_DE.UTF-8", "English text; German dates, euro, A4, metric"}},
	{"English (US), Thai formats", regionProfile{"en_US.UTF-8", "th_TH.UTF-8", "English text; Thai dates (Buddhist-era years), baht, A4, metric"}},
	{"Nederlands everywhere", regionProfile{"nl_NL.UTF-8", "", "Dutch language and formats"}},
	{"Deutsch everywhere", regionProfile{"de_DE.UTF-8", "", "German language and formats"}},
}

var lcKeys = []string{"LC_ADDRESS", "LC_IDENTIFICATION", "LC_MEASUREMENT", "LC_MONETARY", "LC_NAME",
	"LC_NUMERIC", "LC_PAPER", "LC_TELEPHONE", "LC_TIME"}

const (
	optLang    = "i18n.defaultLocale"
	optFormats = "i18n.extraLocaleSettings"
)

func isLocaleOption(name string) bool {
	return name == optLang || strings.HasPrefix(name, optFormats+".")
}

// applyRegion turns a profile into pending changes: the language, and the
// regional formats as one block (or no block when they follow the language).
func (m *Model) applyRegion(p regionProfile) {
	if v, _ := m.effective(optindex.Option{Name: optLang}); strings.Trim(strings.TrimSpace(v), `"`) == p.Lang && m.has(optLang) {
		m.setPending(optLang, nil)
	} else {
		m.setPending(optLang, &app.Change{Option: optLang, Value: p.Lang})
	}
	block := false
	for _, k := range lcKeys {
		m.setPending(optFormats+"."+k, nil)
		block = block || m.has(optFormats+"."+k)
	}
	m.setPending(optFormats, nil)
	switch {
	case p.Formats == "" && block:
		m.setPending(optFormats, &app.Change{Option: optFormats, Unset: true})
	case p.Formats == "":
	case block:
		// keep the block where it is; change its entries
		for _, k := range lcKeys {
			m.setPending(optFormats+"."+k, &app.Change{Option: optFormats + "." + k, Value: p.Formats})
		}
	default:
		all := map[string]any{}
		for _, k := range lcKeys {
			all[k] = p.Formats
		}
		m.setPending(optFormats, &app.Change{Option: optFormats, Value: all})
	}
}

// regionIs reports whether the configuration (with pending changes) matches
// a profile.
func (m *Model) regionIs(p regionProfile) bool {
	val := func(name string) string {
		v, _ := m.effective(optindex.Option{Name: name})
		return strings.Trim(strings.TrimSpace(v), `"`)
	}
	lang := val(optLang)
	if lang == "" || lang == "null" {
		lang = "en_US.UTF-8" // the NixOS default
	}
	if lang != p.Lang {
		return false
	}
	want := p.Formats
	for _, k := range lcKeys {
		got := val(optFormats + "." + k)
		if c, ok := m.optCh[optFormats]; ok {
			if c.Unset {
				got = ""
			} else if all, ok := c.Value.(map[string]any); ok {
				got, _ = all[k].(string)
			}
		}
		if got == "" || got == "null" {
			got = ""
		}
		if got != want && !(want == "" && got == p.Lang) {
			return false
		}
	}
	return true
}

const regionChap = "Language, Time & Keyboard"

func (m *Model) langOption() optindex.Option {
	if m.ox != nil {
		if o, ok := m.ox.Lookup(optLang); ok {
			return o
		}
	}
	return optindex.Option{Name: optLang, Type: "string", Default: `"en_US.UTF-8"`}
}

// regionNow names the profile the configuration matches, or describes it.
func (m *Model) regionNow() string {
	for _, r := range regionProfiles {
		if m.regionIs(r.P) {
			return r.Label
		}
	}
	return "your own combination"
}

const programsChap = "Program settings"

// serverChaps are chapters about running servers. Desktop users rarely need
// them; when you have nothing in them they wait in one folded chapter.
// (Home-server software is in the Store under Home server.)
var serverChaps = map[string]bool{
	"Web Servers": true, "Web Applications": true, "Databases": true, "Mail": true,
	"Monitoring & Logging": true, "Servers & Clusters": true, "Development": true, "Chat & Communication": true,
}

const serverFold = "Server software"
