package pkgindex

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The catalogue overlay adds what NixOS's package list does not have: per
// program its kind (app, cli, …), group, a popularity score and search
// keywords. It is built by the maintainer pipeline in tools/catalog from
// public popularity numbers (Debian popcon, Homebrew, Flathub) and labels
// written by Claude Haiku there; gennix only reads it. Nothing here calls any
// network service or AI.
//
//go:embed overlay.tsv.gz
var overlayGz []byte

// favorites.tsv: programs picked by hand (see the file). They get a star and
// rank as the most used.
//
//go:embed favorites.tsv
var favoritesTSV string

// Info is the overlay entry of one program.
type Info struct {
	Family   string // variants share one: libreoffice-fresh and -still are libreoffice
	Kind     string // app, tui, cli, service, lib, base, font, theme
	Group    string // e.g. "Graphics & Photos"
	Score    int    // popularity 0..100
	Keywords []string
	Blurb    string // plain description of at most ~12 words
	Favorite bool   // picked by hand (favorites.tsv): shown with a star
}

// Groups is the order groups are shown in.
var Groups = []string{"Internet & Browsers", "Chat & Communication", "Mail", "Office & Writing", "Graphics & Photos",
	"Music & Audio", "Video", "Games", "Development", "Terminal tools", "System & Hardware", "Security & Privacy",
	"Files & Sync", "Science & Education", "Fonts & Themes", "Desktop", "Servers & Services"}

var (
	overlayOnce sync.Once
	overlay     map[string]Info
)

func loadOverlay() map[string]Info {
	overlayOnce.Do(func() {
		overlay = map[string]Info{}
		z, err := gzip.NewReader(bytes.NewReader(overlayGz))
		if err != nil {
			return
		}
		sc := bufio.NewScanner(z)
		sc.Buffer(make([]byte, 1<<16), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "#") {
				continue
			}
			f := strings.Split(line, "\t")
			if len(f) < 7 {
				continue
			}
			score, _ := strconv.Atoi(f[4])
			var kws []string
			if f[5] != "" {
				kws = strings.Split(f[5], "|")
			}
			overlay[f[0]] = Info{Family: f[1], Kind: f[2], Group: f[3], Score: score, Keywords: kws, Blurb: f[6]}
		}
		addFavorites(overlay, favoritesTSV)
	})
	return overlay
}

// Info returns the overlay entry of a package, if it has one.
func (ix *Index) Info(attr string) (Info, bool) {
	i, ok := loadOverlay()[attr]
	return i, ok
}

// appSets are package sets that hold applications; other attribute paths
// with a dot (python3Packages.requests, …) are libraries of a language.
var appSets = []string{"kdePackages.", "xfce.", "mate.", "lxqt.", "pantheon.", "cinnamon.", "gnome.", "libsForQt5.", "plasma5Packages."}

// IsLibrary: an attribute of a language package set (python313Packages.requests).
func IsLibrary(attr string) bool { return librarySet(attr) }

func librarySet(attr string) bool {
	if !strings.Contains(attr, ".") {
		return false
	}
	for _, s := range appSets {
		if strings.HasPrefix(attr, s) && strings.Count(attr, ".") == 1 {
			return false
		}
	}
	return true
}

// variantSuffix: the same rule as tools/catalog (keep them in step).
var variantSuffix = regexp.MustCompile(`(-unwrapped|-bin|-light|-lite|-fresh|-still|-qt[0-9]*|-gtk[0-9]*|-headless|-minimal|-full|-wayland|-x11|-beta|-nightly|-canary|-dev|-git|-ng|-esr|-with-plugins|-small|-mobile|_[0-9_]+|-[0-9][0-9.]*|[0-9]+)$`)

// Family is the program a package is a variant of.
func Family(attr string) string {
	if i, ok := loadOverlay()[attr]; ok && i.Family != "" {
		return i.Family
	}
	n := strings.ToLower(attr[strings.LastIndex(attr, ".")+1:])
	for {
		m := variantSuffix.ReplaceAllString(n, "")
		if m == n || m == "" {
			return n
		}
		n = m
	}
}

var kindWeight = map[string]float64{"app": 1.0, "tui": 0.9, "cli": 0.85, "service": 0.7, "font": 0.6, "theme": 0.6, "lib": 0.3, "base": 0.2}

// stem strips one common ending (the same as replacing (ing|er|ers|or|ors|s)$,
// without a regular expression: this runs for every word of 150,000 packages).
func stem(w string) string {
	for _, suf := range []string{"ing", "ers", "ors", "er", "or", "s"} {
		if strings.HasSuffix(w, suf) {
			return w[:len(w)-len(suf)]
		}
	}
	return w
}

// words splits text into lower-case words, with a light stemming so that
// "editor" finds "editing" and "players" finds "player".
func words(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if len(w) > 3 {
			w = stem(w)
		}
		out = append(out, w)
	}
	return out
}

// relevance of a package for a query, 0..1: exact name, a keyword that is
// the query, the phrase in the description, or the share of query words.
func relevance(q string, qw []string, p Pkg, info Info, has bool, stems string) float64 {
	name := strings.ToLower(p.Attr[strings.LastIndex(p.Attr, ".")+1:])
	if name == q || strings.ToLower(p.Attr) == q {
		return 1
	}
	// the start of the name: what you have typed so far ("icec", "thunderb")
	if !strings.Contains(q, " ") && strings.HasPrefix(name, q) {
		return 0.95
	}
	if has {
		for _, k := range info.Keywords {
			if k == q {
				return 1
			}
			if wordStart(k, q) {
				return 0.9
			}
		}
	}
	// a word that starts with it ("ice" in "Icecast server", not in "service")
	text := strings.ToLower(p.Desc + " " + info.Blurb)
	if wordStart(text, q) {
		return 0.8
	}
	// inside the name ("castice"): after every word that starts with it
	if !strings.Contains(q, " ") && len(q) >= 3 && strings.Contains(name, q) {
		return 0.55
	}
	hit := 0
	for _, w := range qw {
		if strings.Contains(stems, " "+w+" ") {
			hit++
		}
	}
	return 0.6 * float64(hit) / float64(len(qw))
}

// Search ranks packages for a newcomer: how well they match (name, keywords,
// description) times how commonly they are used, with applications before
// command-line tools and libraries only when asked for by name. One package
// per program: variants (libreoffice-fresh, yt-dlp-light) collapse into the
// most used one.
func (ix *Index) Search(query string, limit int) []Pkg {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	qw := words(q)
	ov := loadOverlay()
	type hit struct {
		i     int
		score float64
	}
	best := map[string]hit{} // per family
	consider := func(i int) {
		p := ix.Pkgs[i]
		info, has := ov[p.Attr]
		exact := ix.name[i] == q || ix.lowerAttr[i] == q
		kind := info.Kind
		if !has && librarySet(p.Attr) {
			kind = "lib"
		}
		if (kind == "lib" || kind == "base") && !exact {
			return // libraries and plumbing only when asked for by name
		}
		rel := relevance(q, qw, p, info, has, ix.stems[i])
		if has && rel < 0.9 && !exact {
			rel *= 0.75 // a word match, but its own keywords say it is something else
		}
		if rel < 0.5 {
			return
		}
		kw := 0.8 // unknown kind
		if has {
			kw = kindWeight[info.Kind]
		}
		if exact {
			kw = 1
		}
		s := rel * kw * (0.35 + 0.65*float64(info.Score)/100)
		// ranks: the very name you typed, then names that start with it, then
		// the rest; a package inside a set (emacsPackages.steam,
		// rPackages.ICE) the catalogue knows nothing about gets no rank
		inSet := !has && strings.Contains(p.Attr, ".")
		switch {
		case inSet && exact:
			s = 2.1 // asked for by name (requests), after names that start with it
		case inSet:
			s *= 0.9
		case exact:
			s = 3 + float64(info.Score)/1000
		case rel == 0.95:
			s += 2
		}
		fam := ix.family[i]
		if exact {
			fam = "=" + p.Attr // asked for by name: never folded away
		}
		if b, ok := best[fam]; !ok || s > b.score || s == b.score && len(p.Attr) < len(ix.Pkgs[b.i].Attr) {
			best[fam] = hit{i, s}
		}
	}
	if ids := ix.candidates(qw); ids != nil {
		for _, i := range ids {
			if i >= 0 && i < len(ix.Pkgs) && anyIn(ix.hay[i], qw) {
				consider(i)
			}
		}
	} else {
		for i := range ix.Pkgs {
			// cheap filter first: some query word must appear somewhere
			if anyIn(ix.hay[i], qw) {
				consider(i)
			}
		}
	}
	hits := make([]hit, 0, len(best))
	for _, h := range best {
		hits = append(hits, h)
	}
	sort.Slice(hits, func(a, b int) bool {
		if hits[a].score != hits[b].score {
			return hits[a].score > hits[b].score
		}
		return ix.Pkgs[hits[a].i].Attr < ix.Pkgs[hits[b].i].Attr
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Pkg, len(hits))
	for k, h := range hits {
		out[k] = ix.Pkgs[h.i]
	}
	return out
}

func anyIn(hay string, ws []string) bool {
	for _, w := range ws {
		if strings.Contains(hay, w) {
			return true
		}
	}
	return false
}

// GroupCount is how many programs a group shows when browsing.
type GroupCount struct {
	Name      string
	Apps, CLI int
}

// browsable lists the programs of a group of the given kinds that exist in
// this channel, one per family, the most used first.
func (ix *Index) browsable(group string, kinds ...string) []Pkg {
	best := map[string]Pkg{}
	ov := loadOverlay()
	for attr, info := range ov {
		if info.Group != group || !contains(kinds, info.Kind) {
			continue
		}
		p, ok := ix.Lookup(attr)
		if !ok {
			continue // not in this NixOS version
		}
		if b, ok := best[info.Family]; !ok || info.Score > ov[b.Attr].Score || info.Score == ov[b.Attr].Score && len(attr) < len(b.Attr) {
			best[info.Family] = p
		}
	}
	out := make([]Pkg, 0, len(best))
	for _, p := range best {
		out = append(out, p)
	}
	sort.Slice(out, func(a, b int) bool {
		sa, sb := ov[out[a].Attr].Score, ov[out[b].Attr].Score
		if sa != sb {
			return sa > sb
		}
		return out[a].Attr < out[b].Attr
	})
	return out
}

// Browse returns n programs of a group from offset on, and how many there are.
// kinds is "app" for applications or "cli" for terminal programs (cli + tui).
func (ix *Index) Browse(group, kinds string, offset, n int) ([]Pkg, int) {
	k := []string{"app"}
	if kinds == "cli" {
		k = []string{"cli", "tui"}
	}
	all := ix.browsable(group, k...)
	if offset >= len(all) {
		return nil, len(all)
	}
	return all[offset:min(offset+n, len(all))], len(all)
}

// GroupCounts lists every group with how many applications and terminal
// programs it shows.
func (ix *Index) GroupCounts() []GroupCount {
	ix.countOnce.Do(func() {
		for _, g := range Groups {
			ix.counts = append(ix.counts, GroupCount{g, len(ix.browsable(g, "app")), len(ix.browsable(g, "cli", "tui"))})
		}
	})
	return ix.counts
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// wordStart: q occurs in text at the start of a word.
func wordStart(text, q string) bool {
	for i := 0; i <= len(text); {
		j := strings.Index(text[i:], q)
		if j < 0 {
			return false
		}
		j += i
		if j == 0 || !isWordByte(text[j-1]) {
			return true
		}
		i = j + 1
	}
	return false
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// addFavorites marks the hand-picked programs: a star, the top score, and
// what the catalogue lacks for them (kind, group, keywords, plain words).
func addFavorites(ov map[string]Info, tsv string) {
	for _, line := range strings.Split(tsv, "\n") {
		f := strings.Split(line, "\t")
		if strings.HasPrefix(line, "#") || len(f) < 3 || f[0] == "" {
			continue
		}
		in := ov[f[0]]
		in.Favorite, in.Score = true, 100
		if in.Kind == "" || in.Kind == "lib" || in.Kind == "base" {
			in.Kind = "app"
		}
		if in.Group == "" {
			in.Group = f[1]
		}
		for _, k := range strings.Split(f[2], "|") {
			if k != "" && !slices.Contains(in.Keywords, k) {
				in.Keywords = append(in.Keywords, k)
			}
		}
		if len(f) > 3 && f[3] != "" {
			in.Blurb = f[3]
		}
		ov[f[0]] = in
	}
}

// Favorites lists the hand-picked programs (favorites.tsv).
func Favorites() []string {
	var out []string
	for _, line := range strings.Split(favoritesTSV, "\n") {
		if f := strings.Split(line, "\t"); !strings.HasPrefix(line, "#") && len(f) >= 3 && f[0] != "" {
			out = append(out, f[0])
		}
	}
	return out
}

// IsFavorite: the program is one of the hand-picked favorites.
func IsFavorite(attr string) bool { return loadOverlay()[attr].Favorite }
