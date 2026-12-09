package ui

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"gennix/internal/app"
	"gennix/internal/optindex"
)

// The region screen: language, time zone and every regional format on one
// screen, as what you see (24-hour clock, euro, years as 2026, …) instead of
// ten locale names. Choosing an outcome finds the locale that gives it and
// writes that to the one setting it belongs to (LC_TIME, LC_MONETARY, …);
// LC_TIME decides several outcomes at once, so the others are kept where a
// locale allows it, and the picker says what else would change.

type aspect struct {
	key   string
	label string
	lc    []string // the settings it writes; "LANG" is i18n.defaultLocale
	about string
}

const optTimeZone = "time.timeZone"

var aspects = []aspect{
	{"lang", "Language", []string{"LANG"}, "The language of menus, messages and manuals. Every format below follows it unless it is set apart."},
	{"tz", "Time zone", nil, "What time it is. The formats below only change how a time looks."},
	{"clock", "Clock", []string{"LC_TIME"}, "24-hour (14:05) or 12-hour (2:05 PM) times."},
	{"order", "Dates", []string{"LC_TIME"}, "The order of day, month and year in short dates."},
	{"era", "Years", []string{"LC_TIME"}, "Which years dates show: 2026, or another era (the Thai Buddhist era shows 2569)."},
	{"week", "Week starts", []string{"LC_TIME"}, "The first day of the week in calendars."},
	{"names", "Day and month names", []string{"LC_TIME"}, "The language of day and month names (Saturday, March), also when the rest is in another language."},
	{"numbers", "Numbers", []string{"LC_NUMERIC"}, "Decimal comma or point, and how thousands are separated. Some scripts misread numbers with a decimal comma."},
	{"money", "Money", []string{"LC_MONETARY"}, "The currency and how amounts are written."},
	{"paper", "Paper", []string{"LC_PAPER"}, "The default paper size when printing."},
	{"units", "Units", []string{"LC_MEASUREMENT"}, "Metric, or US units (inches, pounds)."},
	{"other", "Addresses and phones", []string{"LC_ADDRESS", "LC_TELEPHONE", "LC_NAME", "LC_IDENTIFICATION"},
		"How addresses, phone numbers and name titles are written. Few programs use these."},
}

var timeAspects = map[string]bool{"clock": true, "order": true, "era": true, "week": true, "names": true}

func aspectOf(key string) aspect {
	for _, a := range aspects {
		if a.key == key {
			return a
		}
	}
	return aspect{}
}

// regionChoice is a value in a region picker: an outcome and the locale
// that gives it.
type regionChoice struct {
	key, loc, val string
}

// regionPick marks the pickers of the region screen (pickOpt.Name).
const regionPick = "region:"

// openRegion opens the region screen, on the row of the setting the user
// came from, if any.
func (m *Model) openRegion(from string) {
	m.open(vRegion, nil, nil)
	want := ""
	switch {
	case from == optLang:
		want = "lang"
	case from == optTimeZone:
		want = "tz"
	case strings.HasPrefix(from, optFormats+"."):
		k := strings.TrimPrefix(from, optFormats+".")
		for _, a := range aspects {
			if len(a.lc) > 0 && a.lc[0] == k || len(a.lc) > 1 && strings.Contains(strings.Join(a.lc, " "), k) {
				want = a.key
				break
			}
		}
	}
	for i, e := range m.entries {
		if e.kind == eAspect && (e.short == want || want == "") {
			m.cursor = i
			break
		}
	}
}

func (m *Model) buildRegion() {
	head := func(s string) { m.entries = append(m.entries, entry{kind: eHead, chap: s}) }
	row := func(k string) { m.entries = append(m.entries, entry{kind: eAspect, short: k}) }
	head("Language and time")
	row("lang")
	row("tz")
	head("How dates and times look")
	for _, k := range []string{"clock", "order", "era", "week", "names"} {
		row(k)
	}
	head("Numbers, money and printing")
	for _, k := range []string{"numbers", "money", "paper", "units", "other"} {
		row(k)
	}
	head("Ready-made combinations")
	m.entries = append(m.entries, entry{kind: eAspect, short: "presets"})
}

// localeVals is every locale setting as it will be: LANG and the LC_*
// (those not set apart follow LANG). over replaces some, for a preview.
func (m *Model) localeVals(over map[string]string) map[string]string {
	val := func(name string) string {
		v, _ := m.effective(optindex.Option{Name: name})
		v = strings.Trim(strings.TrimSpace(v), `"`)
		if v == "null" {
			return ""
		}
		return v
	}
	out := map[string]string{"LANG": val(optLang)}
	if out["LANG"] == "" {
		out["LANG"] = "en_US.UTF-8" // the NixOS default
	}
	if v, ok := over["LANG"]; ok {
		out["LANG"] = v
	}
	block, hasBlock := m.optCh[optFormats]
	for _, k := range lcKeys {
		got := val(optFormats + "." + k)
		if hasBlock {
			got = ""
			if all, ok := block.Value.(map[string]any); ok && !block.Unset {
				got, _ = all[k].(string)
			}
		}
		if v, ok := over[k]; ok {
			got = v
		}
		if got == "" {
			got = out["LANG"]
		}
		out[k] = got
	}
	return out
}

// setApart reports whether an LC_* setting has its own value (as it will be).
func (m *Model) setApart(k string) bool {
	if c, ok := m.optCh[optFormats]; ok {
		all, _ := c.Value.(map[string]any)
		return !c.Unset && all[k] != nil
	}
	v, _ := m.effective(optindex.Option{Name: optFormats + "." + k})
	v = strings.Trim(strings.TrimSpace(v), `"`)
	return v != "" && v != "null"
}

func formatOf(loc string) optindex.LocaleFormat {
	f, ok := optindex.LocaleFormatOf(loc)
	if !ok {
		f.Locale = loc
	}
	return f
}

var orderWords = map[string]string{"DMY": "day-month-year", "MDY": "month-day-year", "YMD": "year-month-day"}

// outcome is what an aspect looks like with these settings, and its value
// (what a choice compares).
func (m *Model) outcome(key string, vals map[string]string) (text, val string) {
	a := aspectOf(key)
	var f optindex.LocaleFormat
	if len(a.lc) > 0 {
		f = formatOf(vals[a.lc[0]])
	}
	switch key {
	case "lang":
		return strings.TrimSpace(f.Language + " · " + f.Locale), f.Locale
	case "tz":
		v, _ := m.effective(optindex.Option{Name: optTimeZone})
		v = strings.Trim(strings.TrimSpace(v), `"`)
		if v == "" || v == "null" {
			return "UTC (not set)", ""
		}
		return v, v
	case "clock":
		return map[string]string{"24": "24-hour", "12": "12-hour (AM/PM)"}[f.Clock] + " · " + f.Time, f.Clock
	case "order":
		return orderWords[f.Order] + " · " + f.Date, f.Order
	case "era":
		if f.Era {
			return "another era · " + f.Date, "era"
		}
		return "2026 (the common era)", "common"
	case "week":
		return f.WeekStart, f.WeekStart
	case "names":
		return f.Names + " · " + f.Language, f.Lang()
	case "numbers":
		return f.Number, f.Decimal + f.Thousands
	case "money":
		return f.Money + " · " + currencyName(f.Currency), f.Currency + f.Money
	case "paper":
		return f.Paper, f.Paper
	case "units":
		return map[string]string{"metric": "metric", "US": "US (inches, pounds)"}[f.Units], f.Units
	case "other":
		s := f.Country
		if f.Phone != "" {
			s += " · phone " + f.Phone
		}
		return s, f.CountryCode()
	case "presets":
		return m.regionNow(), ""
	}
	return "", ""
}

var currencies = map[string]string{"EUR": "euro", "USD": "US dollar", "GBP": "pound", "THB": "baht", "JPY": "yen",
	"CHF": "Swiss franc", "DKK": "Danish krone", "SEK": "Swedish krona", "NOK": "Norwegian krone", "PLN": "złoty",
	"CZK": "Czech koruna", "INR": "rupee", "CNY": "yuan", "AUD": "Australian dollar", "CAD": "Canadian dollar",
	"NZD": "New Zealand dollar", "BRL": "real", "RUB": "ruble", "TRY": "lira", "KRW": "won", "IDR": "rupiah",
	"MXN": "Mexican peso", "ZAR": "rand", "HUF": "forint", "UAH": "hryvnia", "ILS": "shekel", "VND": "đồng",
	"PHP": "Philippine peso", "MYR": "ringgit", "SGD": "Singapore dollar", "HKD": "Hong Kong dollar", "TWD": "Taiwan dollar"}

func currencyName(code string) string {
	if n, ok := currencies[code]; ok {
		return n + " (" + code + ")"
	}
	return code
}

// regionChoices are the outcomes a row can take, each with the locale that
// gives it.
func (m *Model) regionChoices(key string) []optindex.Choice {
	vals := m.localeVals(nil)
	lang := formatOf(vals["LANG"]).Lang()
	a := aspectOf(key)
	var out []optindex.Choice
	seen := map[string]bool{}
	add := func(f optindex.LocaleFormat, label, note string) {
		_, v := m.outcome(key, map[string]string{a.lc[0]: f.Locale, "LANG": f.Locale})
		if seen[v] {
			return
		}
		seen[v] = true
		out = append(out, optindex.Choice{Value: regionChoice{key, f.Locale, v}, Label: label, Note: note})
	}
	all := optindex.LocaleFormats()
	switch {
	case key == "lang":
		for _, f := range all {
			if !strings.Contains(f.Locale, "@") {
				add(f, f.Locale, f.Language+" · "+f.Country)
			}
		}
		sortChoices(out, lang)
	case timeAspects[key]:
		cur := formatOf(vals["LC_TIME"])
		era := cur.Era
		wish := optindex.TimeWish{Clock: cur.Clock, Order: cur.Order, WeekStart: cur.WeekStart, Lang: cur.Lang(), Era: &era}
		values := map[string]bool{}
		for _, f := range all {
			_, v := m.outcome(key, map[string]string{"LC_TIME": f.Locale})
			values[v] = true
		}
		var vs []string
		for v := range values {
			vs = append(vs, v)
		}
		sort.Strings(vs)
		for _, v := range vs {
			f, ok := optindex.BestTime(func(f optindex.LocaleFormat) bool {
				_, got := m.outcome(key, map[string]string{"LC_TIME": f.Locale})
				return got == v
			}, wish, lang, cur.Locale)
			if !ok {
				continue
			}
			text, _ := m.outcome(key, map[string]string{"LC_TIME": f.Locale})
			note := "LC_TIME " + f.Locale
			if also := timeDiff(key, cur, f); also != "" {
				note += " · also: " + also
			}
			add(f, text, note)
		}
		if key == "names" {
			sortChoices(out, lang)
		}
	default:
		k := a.lc[0]
		cur := formatOf(vals[k])
		groups := map[string]bool{}
		for _, f := range all {
			_, v := m.outcome(key, map[string]string{k: f.Locale})
			groups[v] = true
		}
		for v := range groups {
			f, ok := optindex.Best(func(f optindex.LocaleFormat) bool {
				_, got := m.outcome(key, map[string]string{k: f.Locale})
				return got == v
			}, lang, cur.Locale)
			if !ok {
				continue
			}
			text, _ := m.outcome(key, map[string]string{k: f.Locale})
			note := strings.Join(a.lc, ", ") + " " + f.Locale
			if key == "money" || key == "other" {
				note = "as in " + f.Country + " · " + note
			}
			add(f, text, note)
		}
		sort.Slice(out, func(i, j int) bool {
			ci, cj := out[i].Value.(regionChoice), out[j].Value.(regionChoice)
			pi, pj := formatOf(ci.loc).Lang() == lang, formatOf(cj.loc).Lang() == lang
			if pi != pj {
				return pi
			}
			return out[i].Label < out[j].Label
		})
	}
	return out
}

// sortChoices puts the choices in the language lang first.
func sortChoices(cs []optindex.Choice, lang string) {
	sort.SliceStable(cs, func(i, j int) bool {
		li := formatOf(cs[i].Value.(regionChoice).loc).Lang() == lang
		lj := formatOf(cs[j].Value.(regionChoice).loc).Lang() == lang
		if li != lj {
			return li
		}
		return cs[i].Label < cs[j].Label
	})
}

// timeDiff names what else changes when LC_TIME goes from a to b.
func timeDiff(key string, a, b optindex.LocaleFormat) string {
	var d []string
	if key != "clock" && a.Clock != b.Clock {
		d = append(d, map[string]string{"24": "24-hour clock", "12": "12-hour clock"}[b.Clock])
	}
	if key != "order" && a.Order != b.Order {
		d = append(d, orderWords[b.Order])
	}
	if key != "era" && a.Era != b.Era {
		d = append(d, map[bool]string{true: "years in another era", false: "years as 2026"}[b.Era])
	}
	if key != "week" && a.WeekStart != b.WeekStart {
		d = append(d, "week starts "+b.WeekStart)
	}
	if key != "names" && a.Lang() != b.Lang() {
		d = append(d, "names in "+b.Language)
	}
	return strings.Join(d, ", ")
}

// startRegionPick opens the picker of a row.
func (m *Model) startRegionPick(key string) {
	switch key {
	case "tz":
		o := optindex.Option{Name: optTimeZone, Type: "null or string", Default: "null"}
		if m.ox != nil {
			if x, ok := m.ox.Lookup(optTimeZone); ok {
				o = x
			}
		}
		if set, ok := m.a.Choices(context.Background(), o); ok {
			m.startPick(o, set)
		}
		return
	case "presets":
		var cs []optindex.Choice
		for _, r := range regionProfiles {
			cs = append(cs, optindex.Choice{Value: r.P, Label: r.Label, Note: r.P.Note})
		}
		m.startPick(optindex.Option{Name: regionPick + key, Type: "string"}, app.ChoiceSet{Choices: cs, Domain: optindex.Domain{Name: "fixed", Exhaustive: true}})
		return
	}
	m.startPick(optindex.Option{Name: regionPick + key, Type: "string"},
		app.ChoiceSet{Choices: m.regionChoices(key), Domain: optindex.Domain{Name: "fixed", Exhaustive: true}})
}

// applyRegionChoice writes the locale of a chosen outcome.
func (m *Model) applyRegionChoice(c regionChoice) {
	a := aspectOf(c.key)
	vals := m.localeVals(nil)
	for _, k := range a.lc {
		if vals[k] == c.loc {
			continue
		}
		if k == "LANG" {
			if b, ok := m.cur[optLang]; ok && strings.Trim(strings.TrimSpace(b.Value), `"`) == c.loc {
				m.setPending(optLang, nil)
			} else {
				m.setPending(optLang, &app.Change{Option: optLang, Value: c.loc})
			}
			continue
		}
		m.setLocaleKey(k, c.loc)
	}
}

// setLocaleKey sets one LC_* setting: inside a pending block, as a setting
// of the block in the file, or as a new block.
func (m *Model) setLocaleKey(k, loc string) {
	name := optFormats + "." + k
	if c, ok := m.optCh[optFormats]; ok {
		all := map[string]any{}
		if v, ok := c.Value.(map[string]any); ok && !c.Unset {
			all = maps.Clone(v)
		}
		all[k] = loc
		m.setPending(optFormats, &app.Change{Option: optFormats, Value: all})
		return
	}
	block := false
	for _, x := range lcKeys {
		block = block || m.has(optFormats+"."+x)
	}
	if !block {
		m.setPending(optFormats, &app.Change{Option: optFormats, Value: map[string]any{k: loc}})
		return
	}
	if b, ok := m.cur[name]; ok && strings.Trim(strings.TrimSpace(b.Value), `"`) == loc {
		m.setPending(name, nil)
		return
	}
	m.setPending(name, &app.Change{Option: name, Value: loc})
}

// regionPending reports whether a row has changes that are not applied.
func (m *Model) regionPending(key string) bool {
	if key == "tz" {
		_, ok := m.optCh[optTimeZone]
		return ok
	}
	for _, k := range aspectOf(key).lc {
		if k == "LANG" {
			if _, ok := m.optCh[optLang]; ok {
				return true
			}
			continue
		}
		if _, ok := m.optCh[optFormats+"."+k]; ok {
			return true
		}
		if c, ok := m.optCh[optFormats]; ok {
			all, _ := c.Value.(map[string]any)
			if c.Unset || all[k] != nil {
				return true
			}
		}
	}
	return false
}

// regionSource says where a row's value comes from.
func (m *Model) regionSource(key string, vals map[string]string) string {
	a := aspectOf(key)
	switch {
	case key == "tz":
		return optTimeZone
	case key == "presets":
		return ""
	case len(a.lc) == 0:
		return ""
	case a.lc[0] == "LANG":
		return optLang + " = " + vals["LANG"]
	case !m.setApart(a.lc[0]):
		return strings.Join(a.lc, ", ") + " · follows the language"
	}
	return strings.Join(a.lc, ", ") + " = " + vals[a.lc[0]]
}

// regionOverview shows every row with these settings; rows that differ from
// now are marked, so a choice shows everything it changes.
func (m *Model) regionOverview(w int, over map[string]string, mark string) []string {
	now := m.localeVals(nil)
	next := m.localeVals(over)
	var out []string
	for _, a := range aspects {
		if a.key == "tz" {
			continue
		}
		before, _ := m.outcome(a.key, now)
		after, _ := m.outcome(a.key, next)
		label := fmt.Sprintf("%-20s ", a.label)
		pre := "  "
		if a.key == mark {
			pre = sAccent.Render("▸ ")
		}
		line := pre + sSubtle.Render(label)
		if before != after {
			line += sYellow.Render(truncate(after, max(10, w-24)))
		} else {
			line += sText.Render(truncate(after, max(10, w-24)))
		}
		out = append(out, line)
	}
	return out
}

func truncate(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > w-1 {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

const regionFooter = "Formats take effect at your next login. On GNOME, Settings › Region & Language can choose formats per user, and those win."
