package optindex

import (
	"strings"
	"sync"
)

// LocaleFormat is what one glibc locale does to dates, numbers, money, …,
// as glibc itself formats them (choices/locale-examples.tsv, made by
// tools/localeexamples). The example moment is Saturday 7 March 2026, 14:05.
type LocaleFormat struct {
	Locale    string // nl_NL.UTF-8
	Date      string // 07-03-26
	Time      string // 14:05:00
	Names     string // zaterdag, maart
	Clock     string // "24" or "12"
	Order     string // DMY, MDY or YMD
	Era       bool   // years counted in another era (th_TH: 2569)
	WeekStart string // Monday
	Number    string // 1.234.567,89
	Decimal   string // ,
	Thousands string // . ("none" when numbers are not grouped)
	Money     string // € 1.234,50
	Currency  string // EUR
	Paper     string // A4
	Units     string // metric or US
	Country   string // Nederland
	Language  string // Nederlands
	Phone     string // +31
	Title     string // heer
}

// Lang is the language code of the locale: nl for nl_NL.UTF-8.
func (f LocaleFormat) Lang() string { l, _, _ := strings.Cut(f.Locale, "_"); return l }

// CountryCode is the country part of the locale: NL for nl_NL.UTF-8.
func (f LocaleFormat) CountryCode() string {
	_, rest, _ := strings.Cut(f.Locale, "_")
	cc, _, _ := strings.Cut(rest, ".")
	cc, _, _ = strings.Cut(cc, "@")
	return cc
}

var (
	fmtOnce sync.Once
	fmtList []LocaleFormat
	fmtBy   map[string]int
)

// LocaleFormats lists every UTF-8 locale glibc supports, with its formats.
func LocaleFormats() []LocaleFormat {
	fmtOnce.Do(func() {
		b, _ := shipped.ReadFile("choices/locale-examples.tsv")
		fmtBy = map[string]int{}
		for _, l := range strings.Split(string(b), "\n") {
			c := strings.Split(l, "\t")
			if len(c) < 19 || strings.HasPrefix(l, "#") {
				continue
			}
			fmtBy[c[0]] = len(fmtList)
			fmtList = append(fmtList, LocaleFormat{c[0], c[1], c[2], c[3], c[4], c[5], c[6] == "era", c[7],
				c[8], c[9], c[10], c[11], c[12], c[13], c[14], c[15], c[16], c[17], c[18]})
		}
	})
	return fmtList
}

// LocaleFormatOf returns the formats of a locale name as NixOS takes it
// (nl_NL.UTF-8, nl_NL.utf8, nl_NL).
func LocaleFormatOf(name string) (LocaleFormat, bool) {
	all := LocaleFormats()
	name = strings.Trim(strings.TrimSpace(name), `"`)
	for _, n := range []string{name, normalizeCharset(name), baseLocale(name) + ".UTF-8"} {
		if i, ok := fmtBy[n]; ok {
			return all[i], true
		}
	}
	return LocaleFormat{}, false
}

func normalizeCharset(name string) string {
	base, mod, _ := strings.Cut(name, "@")
	l, cs, ok := strings.Cut(base, ".")
	if !ok {
		return name
	}
	if c := strings.ToLower(strings.ReplaceAll(cs, "-", "")); c == "utf8" {
		cs = "UTF-8"
	}
	out := l + "." + cs
	if mod != "" {
		out += "@" + mod
	}
	return out
}

func baseLocale(name string) string {
	l, _, _ := strings.Cut(name, ".")
	l, _, _ = strings.Cut(l, "@")
	return l
}

// A TimeWish is how dates and times should look; empty fields do not matter.
type TimeWish struct {
	Clock, Order, WeekStart, Lang string
	Era                           *bool
}

func (w TimeWish) score(f LocaleFormat) (met, of int) {
	check := func(want, got string) {
		if want != "" {
			of++
			if want == got {
				met++
			}
		}
	}
	check(w.Clock, f.Clock)
	check(w.Order, f.Order)
	check(w.WeekStart, f.WeekStart)
	check(w.Lang, f.Lang())
	if w.Era != nil {
		of++
		if *w.Era == f.Era {
			met++
		}
	}
	return met, of
}

// BestTime finds the locale for LC_TIME that gives the wished dates and
// times. must is the wish the user just made, which has to hold; of the
// others it keeps as many as it can, preferring names in prefer (the
// language), then the locale now in use (keep), then English. It reports
// false when no locale has must.
func BestTime(must func(LocaleFormat) bool, w TimeWish, prefer, keep string) (LocaleFormat, bool) {
	return best(func(f LocaleFormat) (bool, int) {
		if !must(f) {
			return false, 0
		}
		met, _ := w.score(f)
		return true, met
	}, prefer, keep)
}

// Best finds the locale that has must, preferring the language prefer, then
// the locale now in use (keep), then English.
func Best(must func(LocaleFormat) bool, prefer, keep string) (LocaleFormat, bool) {
	return best(func(f LocaleFormat) (bool, int) { return must(f), 0 }, prefer, keep)
}

func best(rate func(LocaleFormat) (bool, int), prefer, keep string) (LocaleFormat, bool) {
	var top LocaleFormat
	found, topScore := false, -1
	for _, f := range LocaleFormats() {
		ok, s := rate(f)
		if !ok || strings.Contains(f.Locale, "@") {
			continue // @euro, @latin, …: variants people do not mean
		}
		s *= 1000
		switch {
		case f.Locale == keep:
			s += 400
		case f.Lang() == prefer:
			s += 200
		}
		if f.Lang() == prefer {
			s += 100
		}
		if f.Lang() == "en" {
			s += 10
		}
		if f.Locale == "en_US.UTF-8" || f.Locale == "en_GB.UTF-8" || f.Locale == "en_IE.UTF-8" {
			s += 5 // the well-known English ones before en_ZW and the like
		}
		if strings.EqualFold(f.Lang(), f.CountryCode()) {
			s += 3 // a country's main language (es_ES before an_ES)
		}
		if s > topScore {
			top, topScore, found = f, s, true
		}
	}
	return top, found
}
