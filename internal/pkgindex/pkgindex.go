// Package pkgindex is the local software catalogue: the package list that
// search.nixos.org uses too (channels.nixos.org/<channel>/packages.json.br),
// parsed as a stream and cached compactly in ~/.cache/gennix.
package pkgindex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	byAttr               map[string]int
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
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "\t", 4)
		if len(parts) == 4 {
			ix.Pkgs = append(ix.Pkgs, Pkg{parts[0], parts[1], parts[2], parts[3]})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	ix.build()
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
	url := "https://channels.nixos.org/" + channel + "/packages.json.br"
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
	for _, p := range pkgs {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.Attr, p.Version, p.Desc, p.Homepage)
	}
	if err := w.Flush(); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return nil, err
	}

	ix := &Index{Channel: channel, Updated: time.Now(), Pkgs: pkgs}
	ix.build()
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
	for i, p := range ix.Pkgs {
		ix.byAttr[p.Attr] = i
		ix.lowerAttr[i] = strings.ToLower(p.Attr)
		ix.lowerDesc[i] = strings.ToLower(p.Desc)
	}
}

func (ix *Index) Lookup(attr string) (Pkg, bool) {
	i, ok := ix.byAttr[attr]
	if !ok {
		return Pkg{Attr: attr}, false
	}
	return ix.Pkgs[i], true
}

// Search ranks: exact name, name prefix, name contains, description contains.
// Every word has to match (in the name or the description).
func (ix *Index) Search(query string, limit int) []Pkg {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil
	}
	type hit struct{ i, score int }
	var hits []hit
	for i := range ix.Pkgs {
		a, d := ix.lowerAttr[i], ix.lowerDesc[i]
		score, ok := 0, true
		for _, w := range words {
			switch {
			case a == w:
			case strings.HasPrefix(a, w):
				score += 1
			case strings.Contains(a, w):
				score += 2
			case strings.Contains(d, w):
				score += 4
			default:
				ok = false
			}
			if !ok {
				break
			}
		}
		if ok {
			hits = append(hits, hit{i, score})
		}
	}
	sort.Slice(hits, func(x, y int) bool {
		hx, hy := hits[x], hits[y]
		if hx.score != hy.score {
			return hx.score < hy.score
		}
		if lx, ly := len(ix.Pkgs[hx.i].Attr), len(ix.Pkgs[hy.i].Attr); lx != ly {
			return lx < ly
		}
		return ix.Pkgs[hx.i].Attr < ix.Pkgs[hy.i].Attr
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
