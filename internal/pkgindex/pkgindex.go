// Package pkgindex is the local software catalogue: the package list that
// search.nixos.org uses too (channels.nixos.org/<channel>/packages.json.br),
// parsed as a stream and cached compactly in ~/.cache/gennix.
package pkgindex

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gennix/internal/fts"
	"gennix/internal/release"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/andybalholm/brotli"
)

type Pkg struct {
	Attr, Version, Desc, Homepage string
}

type Index struct {
	Channel string
	Updated time.Time
	Pkgs    []Pkg

	lowerAttr, lowerDesc []string
	fts                  atomic.Pointer[fts.Index] // full-text index, once built
	closed               atomic.Bool
	byPrefix             map[string][]int // first one and two letters of the name → packages
	name, family         []string         // per package: last part of the name (lower case), and its family
	hay                  []string         // per package: name, description, keywords and blurb, lower-case
	stems                []string         // the same as stemmed words, " w1 w2 … " (computed once)
	byAttr               map[string]int

	countOnce sync.Once
	counts    []GroupCount
}

// DefaultChannel derives the channel from the running system (e.g. nixos-26.11).
func DefaultChannel() string {
	b, err := os.ReadFile("/etc/os-release")
	if err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "VERSION_ID="); ok {
				return "nixos-" + strings.Trim(v, `"`)
			}
		}
	}
	return "nixos-unstable"
}

func CachePath(channel string) (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gennix", "packages-"+channel+".tsv"), nil
}

// endMark starts the last line of the package cache: the number of packages.
const endMark = "#gennix-end"

// headMark is the first line of a cache that ends with endMark (older caches
// have neither and are read as they are, so gennix keeps working offline).
const headMark = "#gennix-packages v2"

// Load reads the cache; returns os.ErrNotExist if there is none yet.
func Load(channel string) (*Index, error) {
	path, err := CachePath(channel)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, _ := f.Stat()
	ix := &Index{Channel: channel, Updated: st.ModTime()}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	complete, marked := true, false
	for sc.Scan() {
		line := sc.Text()
		if line == headMark {
			complete, marked = false, true
			continue
		}
		if n, ok := strings.CutPrefix(line, endMark+"\t"); ok {
			complete = marked && n == strconv.Itoa(len(ix.Pkgs))
			break
		}
		parts := strings.SplitN(line, "\t", 4)
		if len(parts) == 4 {
			ix.Pkgs = append(ix.Pkgs, Pkg{parts[0], parts[1], parts[2], parts[3]})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if !complete {
		// cut short, or written by an older gennix: fetch it again
		return nil, fmt.Errorf("%s is incomplete: %w", path, os.ErrNotExist)
	}
	ix.build()
	ix.attachFTS(path)
	return ix, nil
}

// Ensure loads the cache, downloading it if it does not exist yet.
func Ensure(ctx context.Context, channel string) (*Index, error) {
	ix, err := Load(channel)
	if errors.Is(err, os.ErrNotExist) {
		return Update(ctx, channel)
	}
	return ix, err
}

// Update downloads the current package list and replaces the cache (refresh).
func Update(ctx context.Context, channel string) (*Index, error) {
	return UpdateFrom(ctx, channel, release.ChannelBase+"/"+channel)
}

// UpdateFrom downloads the catalogue published at base (a channel, or one
// release on releases.nixos.org) and records which release it is.
func UpdateFrom(ctx context.Context, channel, base string) (*Index, error) {
	url := base + "/packages.json.br"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "gennix")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	pkgs, err := parse(brotli.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parsing package list: %w", err)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].Attr < pkgs[j].Attr })

	path, err := CachePath(channel)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".packages-*.tsv")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	w := bufio.NewWriter(tmp)
	fmt.Fprintln(w, headMark)
	for _, p := range pkgs {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.Attr, p.Version, p.Desc, p.Homepage)
	}
	// the last line says how many came before it: a file cut short (a crash
	// before the data reached the disk) is noticed and fetched again
	fmt.Fprintf(w, "%s\t%d\n", endMark, len(pkgs))
	if err := w.Flush(); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return nil, err
	}
	release.Record(path, release.Find(resp.Request.URL.String()))

	ix := &Index{Channel: channel, Updated: time.Now(), Pkgs: pkgs}
	ix.build()
	ix.attachFTS(path)
	return ix, nil
}

// parse streams {"version":..,"packages":{"<attr>":{...}}} (~400 MB of JSON).
func parse(r io.Reader) ([]Pkg, error) {
	dec := json.NewDecoder(r)
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	var pkgs []Pkg
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if tok != "packages" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return nil, err
			}
			continue
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		for dec.More() {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			var e struct {
				Version string `json:"version"`
				Meta    struct {
					Description string          `json:"description"`
					Homepage    json.RawMessage `json:"homepage"`
				} `json:"meta"`
			}
			if err := dec.Decode(&e); err != nil {
				return nil, err
			}
			pkgs = append(pkgs, Pkg{Attr: tok.(string), Version: clean(e.Version),
				Desc: clean(e.Meta.Description), Homepage: homepage(e.Meta.Homepage)})
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
	}
	return pkgs, nil
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// homepage: meta.homepage is either a string or a list of strings.
func homepage(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return clean(s)
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		return clean(list[0])
	}
	return ""
}

func (ix *Index) build() {
	ix.byAttr = make(map[string]int, len(ix.Pkgs))
	ix.lowerAttr = make([]string, len(ix.Pkgs))
	ix.lowerDesc = make([]string, len(ix.Pkgs))
	ix.hay = make([]string, len(ix.Pkgs))
	ix.stems = make([]string, len(ix.Pkgs))
	ix.name = make([]string, len(ix.Pkgs))
	ix.family = make([]string, len(ix.Pkgs))
	ov := loadOverlay()
	for i, p := range ix.Pkgs {
		ix.byAttr[p.Attr] = i
	}
	ix.byPrefix = map[string][]int{}
	for i, p := range ix.Pkgs {
		n := strings.ToLower(p.Attr[strings.LastIndex(p.Attr, ".")+1:])
		for _, k := range []int{1, 2} {
			if len(n) >= k {
				ix.byPrefix[n[:k]] = append(ix.byPrefix[n[:k]], i)
			}
		}
	}
	// the search texts of 150,000 packages, spread over the processor cores
	var wg sync.WaitGroup
	chunk := (len(ix.Pkgs) + runtime.NumCPU() - 1) / runtime.NumCPU()
	for lo := 0; lo < len(ix.Pkgs); lo += chunk {
		hi := min(lo+chunk, len(ix.Pkgs))
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			ix.buildRange(ov, lo, hi)
		}(lo, hi)
	}
	wg.Wait()
}

func (ix *Index) buildRange(ov map[string]Info, lo, hi int) {
	for i := lo; i < hi; i++ {
		p := ix.Pkgs[i]
		ix.lowerAttr[i] = strings.ToLower(p.Attr)
		ix.lowerDesc[i] = strings.ToLower(p.Desc)
		ix.hay[i] = ix.lowerAttr[i] + " " + ix.lowerDesc[i]
		if info, ok := ov[p.Attr]; ok {
			ix.hay[i] += " " + strings.Join(info.Keywords, " ") + " " + strings.ToLower(info.Blurb)
		}
		name := ix.lowerAttr[i][strings.LastIndex(ix.lowerAttr[i], ".")+1:]
		ix.name[i] = name
		ix.family[i] = Family(p.Attr)
		ix.stems[i] = " " + strings.Join(words(ix.hay[i]+" "+name), " ") + " "
	}
}

func (ix *Index) Lookup(attr string) (Pkg, bool) {
	i, ok := ix.byAttr[attr]
	if !ok {
		return Pkg{Attr: attr}, false
	}
	return ix.Pkgs[i], true
}

// Age returns a human-readable age, e.g. "3 days".
func (ix *Index) Age() string { return Age(ix.Updated) }

func Age(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// FromPkgs builds an index from packages in memory (for tests).
func FromPkgs(channel string, pkgs []Pkg) *Index {
	ix := &Index{Channel: channel, Pkgs: pkgs, Updated: time.Now()}
	ix.build()
	return ix
}

// attachFTS opens the full-text index of the catalogue at path, or builds it
// in the background when it is missing or was built from other data;
// searches read every package until it is there.
func (ix *Index) attachFTS(path string) {
	if os.Getenv("GENNIX_NO_FTS") != "" {
		return
	}
	h := sha256.New()
	for _, s := range ix.hay {
		io.WriteString(h, s)
		h.Write([]byte{0})
	}
	sig := "pkgs-v1:" + hex.EncodeToString(h.Sum(nil))
	file := path + ".fts"
	if x, ok := fts.Open(file, sig); ok {
		ix.setFTS(x)
		return
	}
	hay := ix.hay
	builds.Add(1)
	go func() {
		defer builds.Done()
		if fts.Build(file, sig, hay) != nil {
			return
		}
		if x, ok := fts.Open(file, sig); ok {
			ix.setFTS(x)
		}
	}()
}

// candidates: the packages a query can match, from the full-text index when
// it is ready and every word is long enough; nil means "read them all".
func (ix *Index) candidates(qw []string) []int {
	// one or two letters: the names that start with them (the first keys you type)
	if len(qw) == 1 && len(qw[0]) <= 2 {
		if ids, ok := ix.byPrefix[qw[0]]; ok {
			return ids
		}
		return []int{}
	}
	x := ix.fts.Load()
	if x == nil {
		return nil
	}
	for _, w := range qw {
		if !fts.Usable(w) {
			return nil
		}
	}
	ids, err := x.Any(qw)
	if err != nil {
		return nil
	}
	if ids == nil {
		ids = []int{}
	}
	return ids
}

// Release is the NixOS release the cached catalogue came from ("" = unknown).
func Release(channel string) string {
	p, _ := CachePath(channel)
	return release.Of(p)
}

// builds counts full-text indexes being built in the background (tests wait
// for them before their temporary folder is removed).
var builds sync.WaitGroup
