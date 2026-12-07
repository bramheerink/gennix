package optindex

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"

	"bytes"
	_ "embed"
	"gennix/internal/fts"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Option search and browsing put what people actually use first: relevance
// (name, description, plain-language explanation) times usage. Usage is how
// many real configurations set an option (usage.tsv, from tools/optfreq over
// public configurations); the options with a written explanation were chosen
// as relevant for newcomers and count as used too. Nothing here calls any
// network service or AI.
//
//go:embed usage.tsv
var usageTSV []byte

var (
	usageOnce sync.Once
	usageMap  map[string]float64 // option (or group) -> 0..1
)

// groupOf is the part of an option name before its last segment:
// services.openssh for services.openssh.enable.
func groupOf(name string) string {
	if i := strings.LastIndex(name, "."); i > 0 {
		return name[:i]
	}
	return name
}

func loadUsage() map[string]float64 {
	usageOnce.Do(func() {
		counts := map[string]float64{}
		max := 1.0
		sc := bufio.NewScanner(bytes.NewReader(usageTSV))
		for sc.Scan() {
			f := strings.Split(sc.Text(), "\t")
			if len(f) != 2 || strings.HasPrefix(f[0], "#") {
				continue
			}
			n, _ := strconv.Atoi(f[1])
			counts[f[0]] = float64(n)
			max = math.Max(max, float64(n))
		}
		usageMap = map[string]float64{}
		set := func(k string, v float64) {
			if v > usageMap[k] {
				usageMap[k] = v
			}
		}
		for name, n := range counts {
			v := math.Log1p(n) / math.Log1p(max)
			set(name, v)
			set(groupOf(name), v) // a used option makes its group used
		}
		for name := range written() {
			set(name, 0.5)
			set(groupOf(name), 0.5)
		}
	})
	return usageMap
}

// Usage says how commonly an option is set, 0..1: its own usage, or a part
// of its group's (services.openssh.enable profits from services.openssh.*).
func Usage(name string) float64 {
	u := loadUsage()
	return math.Max(u[name], 0.6*u[groupOf(name)])
}

// stem strips one common ending: the same as replacing
// (ing|er|ers|or|ors|s|ic|ically|ion|ions)$ (the longest ending that matches),
// without a regular expression, which was most of the time spent preparing
// the search over 26,000 options.
func stem(w string) string {
	for _, suf := range []string{"ically", "ions", "ing", "ers", "ors", "ion", "er", "or", "ic", "s"} {
		if strings.HasSuffix(w, suf) {
			return w[:len(w)-len(suf)]
		}
	}
	return w
}

// synonyms: the words newcomers type, and the words NixOS uses for them.
var synonyms = map[string][]string{
	"updat":       {"upgrad"},
	"automat":     {"auto"},
	"garbage":     {"gc"},
	"keyboard":    {"xkb", "keymap", "layout"},
	"sound":       {"audio", "pipewire", "pulseaudio"},
	"audio":       {"sound", "pipewire"},
	"print":       {"cups"},
	"wifi":        {"wireless", "networkmanag"},
	"wi":          {"wireless"},
	"login":       {"displaymanag", "getty"},
	"desktop":     {"desktopmanag", "plasma", "gnome"},
	"graphic":     {"gpu", "opengl", "videodriv"},
	"docker":      {"container"},
	"fingerprint": {"fprint"},
	"ssh":         {"openssh"},
	"virtual":     {"virtualis", "libvirt", "virt"},
	"vm":          {"virtualis", "libvirt", "virt"},
	"machin":      {"virtualis", "libvirt"},
	"collect":     {"gc"},
}

// terms splits text into lower-case word stems; option names are split at
// dots and capitals (autoUpgrade: auto upgrade).
func terms(s string) []string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' && i > 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(b.String()), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if len(w) > 3 {
			w = stem(w)
		}
		out = append(out, w)
	}
	return out
}

// Search ranks options: an exact name or last segment first, then how well
// the words match (name, description, explanation) times how commonly the
// option is used. Options that turn something on lead slightly; Advanced ones
// trail slightly.
func (ix *Index) Search(query string, limit int) []Option {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	qt := terms(q)
	ix.searchOnce.Do(ix.buildSearch)
	type hit struct {
		i     int
		score float64
	}
	var hits []hit
	ids := ix.candidates(qt)
	if ids == nil {
		ids = make([]int, len(ix.Opts))
		for i := range ids {
			ids[i] = i
		}
	}
	for _, i := range ids {
		if i < 0 || i >= len(ix.Opts) {
			continue
		}
		o := ix.Opts[i]
		// per query word: found in the option's name (1) or only in its
		// description or explanation (0.5); a synonym counts the same
		sum, found := 0.0, 0
		for _, t := range qt {
			w := 0.0
			for _, alt := range append([]string{t}, synonyms[t]...) {
				switch {
				// at the start of a word: "print" is not in "fprintd"
				case strings.Contains(ix.nameHay[i], " "+alt):
					w = 1
				case w < 0.5 && strings.Contains(ix.hay[i], " "+alt):
					w = 0.5
				}
			}
			if w > 0 {
				sum += w
				found++
			}
		}
		n := ix.lowerName[i]
		qq := strings.ReplaceAll(q, " ", "")
		segs := strings.Split(n, ".")
		// exact: the name itself, the switch of the thing you named
		// (docker: virtualisation.docker.enable), or a top-level setting
		// (hostname: networking.hostName)
		exact := n == q || len(segs) == 3 && segs[1] == qq && segs[2] == "enable" || len(segs) == 2 && segs[1] == qq
		if found == 0 && !exact {
			continue
		}
		var rel float64
		switch {
		case exact:
			rel = 1
		case found < len(qt):
			rel = 0.6 * sum / float64(len(qt)) // not every word: weak
		default:
			rel = 0.65 * sum / float64(len(qt))
			if len(qt) > 1 && strings.Contains(ix.text[i], q) {
				rel = math.Max(rel, 0.6) // the phrase itself (several words), in the description
			}
		}
		if rel < 0.42 {
			continue
		}
		s := rel * (0.3 + 0.7*Usage(o.Name))
		if strings.HasSuffix(n, ".enable") {
			s *= 1.1
		}
		if o.Advanced() {
			s *= 0.9
		}
		if exact {
			s += 1
		}
		hits = append(hits, hit{i, s})
	}
	sort.Slice(hits, func(a, b int) bool {
		if hits[a].score != hits[b].score {
			return hits[a].score > hits[b].score
		}
		return len(ix.Opts[hits[a].i].Name) < len(ix.Opts[hits[b].i].Name)
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Option, len(hits))
	for k, h := range hits {
		out[k] = ix.Opts[h.i]
	}
	return out
}

// buildSearch prepares, once per index, the searchable text per option.
func (ix *Index) buildSearch() {
	ix.hay = make([]string, len(ix.Opts))
	ix.nameHay = make([]string, len(ix.Opts))
	ix.byPrefix = map[string][]int{}
	ix.text = make([]string, len(ix.Opts))
	ex := written()
	for i, o := range ix.Opts {
		text := strings.ToLower(o.Desc)
		if e, ok := ex[o.Name]; ok {
			text += " " + strings.ToLower(e.Text)
		}
		ix.text[i] = text
		ix.hay[i] = " " + strings.Join(terms(o.Name+" "+o.Desc+" "+ex[o.Name].Text), " ") + " " + strings.ToLower(o.Name)
		ix.nameHay[i] = " " + strings.Join(terms(o.Name), " ") + " " + strings.ToLower(strings.ReplaceAll(o.Name, ".", " "))
		for _, w := range strings.Fields(ix.nameHay[i]) {
			for _, k := range []int{1, 2} {
				if len(w) >= k {
					l := ix.byPrefix[w[:k]]
					if len(l) == 0 || l[len(l)-1] != i {
						ix.byPrefix[w[:k]] = append(l, i)
					}
				}
			}
		}
	}
	ix.attachFTS()
}

// ByUsage sorts options in place, the most used first (stable for equal use).
func ByUsage(opts []Option) {
	sort.SliceStable(opts, func(a, b int) bool { return Usage(opts[a].Name) > Usage(opts[b].Name) })
}

// attachFTS opens the full-text index of the option catalogue, or builds it
// in the background; until then searches read every option.
func (ix *Index) attachFTS() {
	if ix.ftsPath == "" || os.Getenv("GENNIX_NO_FTS") != "" {
		return
	}
	docs := make([]string, len(ix.Opts))
	h := sha256.New()
	for i := range ix.Opts {
		docs[i] = ix.nameHay[i] + " " + ix.hay[i]
		io.WriteString(h, docs[i])
		h.Write([]byte{0})
	}
	sig := "opts-v1:" + hex.EncodeToString(h.Sum(nil))
	if x, ok := fts.Open(ix.ftsPath, sig); ok {
		ix.fts.Store(x)
		return
	}
	go func() {
		if fts.Build(ix.ftsPath, sig, docs) != nil {
			return
		}
		if x, ok := fts.Open(ix.ftsPath, sig); ok {
			ix.fts.Store(x)
		}
	}()
}

// candidates: the options a query can match (any of its words or their
// synonyms), from the index when it is ready; nil means "read them all".
func (ix *Index) candidates(qt []string) []int {
	// one or two letters: options with a name word that starts with them
	if len(qt) == 1 && len(qt[0]) <= 2 && len(synonyms[qt[0]]) == 0 {
		if ids, ok := ix.byPrefix[qt[0]]; ok {
			return ids
		}
		return []int{}
	}
	x := ix.fts.Load()
	if x == nil {
		return nil
	}
	var words []string
	for _, t := range qt {
		for _, alt := range append([]string{t}, synonyms[t]...) {
			if !fts.Usable(alt) {
				return nil
			}
			words = append(words, alt)
		}
	}
	ids, err := x.Any(words)
	if err != nil {
		return nil
	}
	if ids == nil {
		ids = []int{}
	}
	return ids
}
