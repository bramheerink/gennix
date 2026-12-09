package optindex

import (
	"bufio"
	"embed"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Choice is one value an option can take, for pickers and validation.
type Choice struct {
	Value any    // what is written: a string, number or bool; nil means "back to the default"
	Label string // what is shown, e.g. th_TH.UTF-8 or Asia/Bangkok
	Note  string // a hint, e.g. "English (US)" for the xkb layout us
}

// Choices returns the fixed set of values an option can take, when known:
// from its type ("one of …") or, for options NixOS types as plain strings,
// from the data the system itself uses (glibc's locales, tzdata's time zones,
// xkeyboard-config's layouts, kbd's keymaps). Everything is read from local
// files; nothing is downloaded.
//
// list is true when the option takes a comma-separated list of choices
// (xkb layouts and options), so a picker can add rather than replace.
func (o Option) Choices() (choices []Choice, list bool, ok bool) {
	t := o.Type
	nullable := strings.HasPrefix(t, "null or ")
	t = strings.TrimPrefix(t, "null or ")
	if strings.HasPrefix(t, "one of ") {
		for _, lit := range splitEnum(strings.TrimPrefix(t, "one of ")) {
			choices = append(choices, Choice{Value: enumValue(lit), Label: strings.Trim(lit, `"`)})
		}
		if nullable {
			choices = append([]Choice{{Value: nil, Label: "(none)", Note: "null: the NixOS default"}}, choices...)
		}
		return choices, false, len(choices) > 0
	}
	switch name := o.Name; {
	case name == "i18n.defaultLocale" || strings.HasPrefix(name, "i18n.extraLocaleSettings."):
		return locales(), false, len(locales()) > 0
	case name == "time.timeZone":
		return timeZones(), false, len(timeZones()) > 0
	case name == "services.xserver.xkb.layout":
		c := xkb("layout")
		return c, true, len(c) > 0
	case name == "services.xserver.xkb.variant":
		c := xkb("variant")
		return c, false, len(c) > 0
	case name == "services.xserver.xkb.options":
		c := xkb("option")
		return c, true, len(c) > 0
	case name == "console.keyMap":
		return keymaps(), false, len(keymaps()) > 0
	case name == "powerManagement.cpuFreqGovernor":
		var c []Choice
		for _, g := range []struct{ v, n string }{
			{"schedutil", "follows the scheduler (a good default)"}, {"powersave", "lowest speed, longest battery"},
			{"performance", "highest speed, most power"}, {"ondemand", "fast when busy"},
			{"conservative", "like ondemand, more gradual"}, {"userspace", "set by a program"},
		} {
			c = append(c, Choice{Value: g.v, Label: g.v, Note: g.n})
		}
		return c, false, true
	}
	return nil, false, false
}

// splitEnum splits `"a", "b", 3` at the commas between literals.
func splitEnum(s string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	for _, r := range s {
		switch {
		case r == '"':
			inQ = !inQ
			cur.WriteRune(r)
		case r == ',' && !inQ:
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, strings.TrimSpace(cur.String()))
	}
	return out
}

func enumValue(lit string) any {
	if strings.HasPrefix(lit, `"`) {
		if s, err := strconv.Unquote(lit); err == nil {
			return s
		}
		return strings.Trim(lit, `"`)
	}
	switch lit {
	case "true":
		return true
	case "false":
		return false
	}
	if f, err := strconv.ParseFloat(lit, 64); err == nil {
		return f
	}
	return lit
}

// Lists shipped with gennix, for values the running system does not hold in
// full (refreshed by the maintainer with tools/catalog).
//
//go:embed choices/*.txt choices/*.tsv
var shipped embed.FS

// storeGlob finds a file in the Nix store; the newest match wins.
var storeGlobs sync.Map

func storeGlob(pattern string) string {
	if v, ok := storeGlobs.Load(pattern); ok {
		return v.(string)
	}
	matches, _ := filepath.Glob(pattern)
	sort.Strings(matches)
	found := ""
	if len(matches) > 0 {
		found = matches[len(matches)-1]
	}
	storeGlobs.Store(pattern, found)
	return found
}

var (
	localeOnce sync.Once
	localeList []Choice
)

// locales are glibc's supported locales, UTF-8 ones first.
func locales() []Choice {
	localeOnce.Do(func() {
		// the system's own list only has the locales it built; glibc's full
		// list ships with gennix
		b, _ := shipped.ReadFile("choices/locales.txt")
		var utf8, other []Choice
		for _, l := range strings.Split(string(b), "\n") {
			name, charset, _ := strings.Cut(l, "/")
			if name == "" || strings.HasPrefix(name, "#") {
				continue
			}
			c := Choice{Value: name, Label: name, Note: localeNote(name)}
			if charset == "UTF-8" {
				utf8 = append(utf8, c)
			} else {
				other = append(other, c)
			}
		}
		localeList = append(utf8, other...)
	})
	return localeList
}

// localeNote names the language and country of common locales.
func localeNote(name string) string {
	lang, rest, _ := strings.Cut(name, "_")
	country, _, _ := strings.Cut(rest, ".")
	country, _, _ = strings.Cut(country, "@")
	l := map[string]string{"en": "English", "nl": "Dutch", "de": "German", "fr": "French", "es": "Spanish", "it": "Italian",
		"pt": "Portuguese", "th": "Thai", "ja": "Japanese", "zh": "Chinese", "ko": "Korean", "ru": "Russian", "pl": "Polish",
		"sv": "Swedish", "da": "Danish", "nb": "Norwegian", "fi": "Finnish", "tr": "Turkish", "ar": "Arabic", "hi": "Hindi",
		"cs": "Czech", "el": "Greek", "he": "Hebrew", "hu": "Hungarian", "id": "Indonesian", "vi": "Vietnamese", "uk": "Ukrainian"}[lang]
	if l == "" {
		return ""
	}
	if country != "" {
		return l + " (" + country + ")"
	}
	return l
}

var (
	tzOnce sync.Once
	tzList []Choice
)

// timeZones are every zone in tzdata (/etc/zoneinfo): zone1970.tab alone
// lists one zone per region and misses valid names like Europe/Amsterdam.
// Its comments describe the zones it does list.
func timeZones() []Choice {
	tzOnce.Do(func() {
		dir := "/etc/zoneinfo"
		if _, err := os.Stat(dir + "/zone1970.tab"); err != nil {
			if f := storeGlob("/nix/store/*-tzdata-*/share/zoneinfo/zone1970.tab"); f != "" {
				dir = filepath.Dir(f)
			}
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real // on NixOS /etc/zoneinfo links into the store
		}
		notes := map[string]string{}
		readLines(filepath.Join(dir, "zone1970.tab"), func(l string) {
			if fs := strings.Split(l, "\t"); len(fs) > 3 && !strings.HasPrefix(l, "#") {
				notes[fs[2]] = fs[3]
			}
		})
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			if d.IsDir() {
				if rel == "posix" || rel == "right" {
					return filepath.SkipDir // copies of the same zones
				}
				return nil
			}
			// zone names: Area/City (and a few single names like UTC)
			first := rel[:1]
			if strings.ContainsAny(rel, ".") || first < "A" || first > "Z" || rel == "SECURITY" {
				return nil
			}
			tzList = append(tzList, Choice{Value: rel, Label: rel, Note: notes[rel]})
			return nil
		})
		sort.Slice(tzList, func(i, j int) bool {
			if (tzList[i].Label == "UTC") != (tzList[j].Label == "UTC") {
				return tzList[i].Label == "UTC" // UTC first
			}
			return tzList[i].Label < tzList[j].Label
		})
	})
	return tzList
}

var (
	xkbOnce sync.Once
	xkbSets map[string][]Choice
)

// xkb reads xkeyboard-config's base.lst: layouts, variants and options with
// their descriptions.
func xkb(section string) []Choice {
	xkbOnce.Do(func() {
		xkbSets = map[string][]Choice{}
		f := storeGlob("/nix/store/*-xkeyboard-config-*/share/X11/xkb/rules/base.lst")
		if f == "" {
			return
		}
		cur := ""
		readLines(f, func(l string) {
			if strings.HasPrefix(l, "! ") {
				cur = strings.TrimPrefix(l, "! ")
				return
			}
			fs := strings.Fields(l)
			if len(fs) < 2 || cur == "" {
				return
			}
			desc := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), fs[0]))
			if cur == "option" && !strings.Contains(fs[0], ":") {
				return // an option group heading, not an option
			}
			xkbSets[cur] = append(xkbSets[cur], Choice{Value: fs[0], Label: fs[0], Note: desc})
		})
	})
	return xkbSets[section]
}

var (
	kmOnce sync.Once
	kmList []Choice
)

// keymaps are the console keymaps kbd ships (us, de-latin1, …).
func keymaps() []Choice {
	kmOnce.Do(func() {
		dir := storeGlob("/nix/store/*-kbd-*/share/keymaps")
		if dir == "" {
			return
		}
		seen := map[string]bool{}
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			n := d.Name()
			for _, ext := range []string{".map.gz", ".map"} {
				if strings.HasSuffix(n, ext) {
					n = strings.TrimSuffix(n, ext)
					if !seen[n] && !strings.Contains(p, "/include/") {
						seen[n] = true
						kmList = append(kmList, Choice{Value: n, Label: n})
					}
				}
			}
			return nil
		})
		sort.Slice(kmList, func(i, j int) bool { return kmList[i].Label < kmList[j].Label })
	})
	return kmList
}

func readLines(path string, fn func(string)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fn(sc.Text())
	}
}

// CheckChoice reports, for an option with a known set of values, whether v is
// one of them; for a comma-separated list every part must be. It returns the
// offending part and the closest known values.
func (o Option) CheckChoice(v any) (bad string, closest []string) {
	choices, list, ok := o.Choices()
	if !ok {
		return "", nil
	}
	s, isStr := v.(string)
	if !isStr {
		return "", nil // enums with numbers or booleans: Validate checks those
	}
	known := map[string]bool{}
	var labels []string
	for _, c := range choices {
		if cs, ok := c.Value.(string); ok {
			known[cs] = true
			labels = append(labels, cs)
		}
	}
	parts := []string{s}
	if list {
		parts = strings.Split(s, ",")
	}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && !known[p] {
			return p, nearest(p, labels, 3)
		}
	}
	return "", nil
}

// nearest finds the values closest to s (case-insensitive edit distance).
// Nearest finds the values closest to s (case-insensitive edit distance).
func Nearest(s string, labels []string, n int) []string { return nearest(s, labels, n) }

func nearest(s string, labels []string, n int) []string {
	type d struct {
		l    string
		dist int
	}
	var ds []d
	ls := strings.ToLower(s)
	for _, l := range labels {
		ll := strings.ToLower(l)
		dist := editDistance(ls, ll)
		if strings.Contains(ll, ls) {
			dist = min(dist, 1)
		}
		ds = append(ds, d{l, dist})
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].dist < ds[j].dist || ds[i].dist == ds[j].dist && ds[i].l < ds[j].l })
	var out []string
	for _, x := range ds {
		if len(out) == n || x.dist > max(2, len(s)/3) {
			break
		}
		out = append(out, x.l)
	}
	return out
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// commonValues are the values most people pick, per option (or kind), in
// order. Pickers show them first.
var commonValues = map[string][]string{
	"locale": {"en_US.UTF-8", "en_GB.UTF-8", "de_DE.UTF-8", "fr_FR.UTF-8", "es_ES.UTF-8", "nl_NL.UTF-8",
		"it_IT.UTF-8", "pt_BR.UTF-8", "ru_RU.UTF-8", "pl_PL.UTF-8", "ja_JP.UTF-8", "zh_CN.UTF-8", "C.UTF-8"},
	"time.timeZone": {"UTC", "Europe/London", "Europe/Amsterdam", "Europe/Berlin", "Europe/Paris", "America/New_York",
		"America/Chicago", "America/Los_Angeles", "Asia/Tokyo", "Asia/Shanghai", "Asia/Kolkata", "Australia/Sydney"},
	"services.xserver.xkb.layout":  {"us", "gb", "de", "fr", "es", "it", "nl", "be", "ch", "se", "no", "dk", "pt", "br", "ru", "jp"},
	"services.xserver.xkb.variant": {"", "intl", "altgr-intl", "dvorak", "colemak", "nodeadkeys"},
	"services.xserver.xkb.options": {"caps:escape", "ctrl:nocaps", "caps:swapescape", "compose:ralt", "grp:alt_shift_toggle", "grp:win_space_toggle", "terminate:ctrl_alt_bksp"},
	"console.keyMap":               {"us", "uk", "de", "de-latin1", "fr", "es", "it", "nl", "be-latin1", "sv-latin1", "no", "dk"},
}

// Common lists the values most people choose for this option, in order,
// with what this machine uses now first. Pickers show them on top (and
// again in the full list).
func (o Option) Common() []string {
	key, now := o.Name, ""
	switch {
	case o.Name == "i18n.defaultLocale" || strings.HasPrefix(o.Name, "i18n.extraLocaleSettings."):
		key, now = "locale", machineLocale()
	case o.Name == "time.timeZone":
		now = machineTimeZone()
	}
	var out []string
	seen := map[string]bool{}
	for _, v := range append([]string{now}, commonValues[key]...) {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// machineTimeZone is the zone this machine uses now (from /etc/localtime).
func machineTimeZone() string {
	t, err := os.Readlink("/etc/localtime")
	if err != nil {
		return ""
	}
	if i := strings.Index(t, "zoneinfo/"); i >= 0 {
		return t[i+len("zoneinfo/"):]
	}
	return ""
}

// machineLocale is the locale this session uses now.
func machineLocale() string {
	for _, k := range []string{"LC_ALL", "LANG"} {
		if v := os.Getenv(k); v != "" && v != "C" {
			return strings.Replace(v, ".utf8", ".UTF-8", 1)
		}
	}
	return ""
}
