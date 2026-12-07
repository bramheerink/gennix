package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
)

// The sources of the popularity numbers. All are public and fetched by the
// maintainer pipeline only; gennix users never contact them for this.
//
//	popcon   Debian popularity contest: people who use a package regularly
//	brew     Homebrew installs on request in the last year (formulae + casks)
//	flathub  Flathub installs in the last month (desktop apps, chosen by users)
const userAgent = "gennix-catalog (+https://github.com/bramheerink/gennix)"

func get(url, dest string) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	f.Close()
	return os.Rename(tmp, dest)
}

// fetch downloads every source into dir.
func fetch(dir, channel string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	steps := [][2]string{
		{"https://channels.nixos.org/" + channel + "/packages.json.br", "packages.json.br"},
		{"https://popcon.debian.org/by_inst.gz", "popcon.gz"},
		{"https://formulae.brew.sh/api/analytics/install-on-request/homebrew-core/365d.json", "brew-formula.json"},
		{"https://formulae.brew.sh/api/analytics/cask-install/homebrew-cask/365d.json", "brew-cask.json"},
		// homepages, to tell same-named programs apart (Homebrew's helm is not
		// the helm synthesizer)
		{"https://formulae.brew.sh/api/formula.json", "brew-formula-info.json"},
		{"https://formulae.brew.sh/api/cask.json", "brew-cask-info.json"},
	}
	for _, s := range steps {
		fmt.Fprintln(os.Stderr, "fetching", s[0])
		if err := get(s[0], filepath.Join(dir, s[1])); err != nil {
			return err
		}
	}
	// Flathub: the popular collection, page by page (politely)
	var all []json.RawMessage
	for page := 1; page <= 40; page++ {
		url := fmt.Sprintf("https://flathub.org/api/v2/collection/popular?page=%d&per_page=250", page)
		tmp := filepath.Join(dir, "flathub-page.json")
		if err := get(url, tmp); err != nil {
			return err
		}
		b, _ := os.ReadFile(tmp)
		os.Remove(tmp)
		var resp struct {
			Hits []json.RawMessage `json:"hits"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			return fmt.Errorf("flathub page %d: %w", page, err)
		}
		all = append(all, resp.Hits...)
		if len(resp.Hits) < 250 {
			break
		}
		time.Sleep(time.Second)
	}
	b, _ := json.Marshal(all)
	fmt.Fprintf(os.Stderr, "flathub: %d apps\n", len(all))
	return os.WriteFile(filepath.Join(dir, "flathub.json"), b, 0o644)
}

// program is a nixpkgs package that can be run (it has a main program).
type program struct {
	Attr, Pname, Desc, Product, Homepage string
}

// appSets are package sets that hold applications, not language libraries.
var appSets = []string{"kdePackages.", "xfce.", "mate.", "lxqt.", "pantheon.", "cinnamon.", "gnome.", "libsForQt5.", "plasma5Packages."}

func appAttr(attr string) bool {
	if !strings.Contains(attr, ".") {
		return true
	}
	for _, s := range appSets {
		if strings.HasPrefix(attr, s) && strings.Count(attr, ".") == 1 {
			return true
		}
	}
	return false
}

func loadPrograms(dir string) ([]program, error) {
	f, err := os.Open(filepath.Join(dir, "packages.json.br"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var raw struct {
		Packages map[string]struct {
			Pname string `json:"pname"`
			Meta  struct {
				Description string          `json:"description"`
				Homepage    json.RawMessage `json:"homepage"`
				MainProgram string          `json:"mainProgram"`
				Broken      bool            `json:"broken"`
				Insecure    bool            `json:"insecure"`
				Available   *bool           `json:"available"`
				Identifiers struct {
					CPEParts struct {
						Product string `json:"product"`
					} `json:"cpeParts"`
				} `json:"identifiers"`
			} `json:"meta"`
		} `json:"packages"`
	}
	if err := json.NewDecoder(brotli.NewReader(f)).Decode(&raw); err != nil {
		return nil, err
	}
	var out []program
	for attr, p := range raw.Packages {
		m := p.Meta
		if !appAttr(attr) || m.MainProgram == "" || m.Broken || m.Insecure || (m.Available != nil && !*m.Available) {
			continue
		}
		out = append(out, program{attr, p.Pname, strings.Join(strings.Fields(m.Description), " "), m.Identifiers.CPEParts.Product, firstURL(m.Homepage)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Attr < out[j].Attr })
	return out, nil
}

func loadPopcon(dir string) map[string]float64 {
	out := map[string]float64{}
	f, err := os.Open(filepath.Join(dir, "popcon.gz"))
	if err != nil {
		return out
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return out
	}
	sc := bufio.NewScanner(z)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 4 || strings.HasPrefix(fs[0], "#") {
			continue
		}
		inst, _ := strconv.Atoi(fs[2])
		vote, _ := strconv.Atoi(fs[3]) // regular users
		out[fs[1]] = float64(vote) + 0.1*float64(inst)
	}
	return out
}

func loadBrew(dir string) map[string]float64 {
	out := map[string]float64{}
	for _, file := range []string{"brew-formula.json", "brew-cask.json"} {
		b, _ := os.ReadFile(filepath.Join(dir, file))
		var raw struct {
			Formulae map[string][]map[string]string `json:"formulae"`
		}
		json.Unmarshal(b, &raw)
		for name, rows := range raw.Formulae {
			for _, r := range rows {
				if r["formula"] == name || r["cask"] == name {
					n, _ := strconv.Atoi(strings.ReplaceAll(r["count"], ",", ""))
					out[name] += float64(n)
				}
			}
		}
	}
	return out
}

// loadFlathub maps likely package names to last month's Flathub installs
// (org.gimp.GIMP -> gimp). Name collisions between unrelated apps are
// possible; the labels' groups catch the worst of them (see build).
func loadFlathub(dir string) (installs map[string]float64, group map[string]string) {
	installs, group = map[string]float64{}, map[string]string{}
	b, _ := os.ReadFile(filepath.Join(dir, "flathub.json"))
	var apps []struct {
		ID       string  `json:"app_id"`
		Name     string  `json:"name"`
		Installs float64 `json:"installs_last_month"`
		Main     string  `json:"main_categories"`
	}
	json.Unmarshal(b, &apps)
	for _, a := range apps {
		segs := strings.Split(a.ID, ".")
		for _, k := range []string{strings.ToLower(segs[len(segs)-1]), strings.ToLower(strings.ReplaceAll(a.Name, " ", "-")), strings.ToLower(strings.ReplaceAll(a.Name, " ", ""))} {
			if a.Installs > installs[k] {
				installs[k], group[k] = a.Installs, a.Main
			}
		}
	}
	return installs, group
}

// percentiles ranks raw counts 0..1 among the given names only; a name a
// source does not know is absent there, not penalised.
func percentiles(names []string, raw map[string]float64) map[string]float64 {
	var have []string
	seen := map[string]bool{}
	for _, n := range names {
		if raw[n] > 0 && !seen[n] {
			have, seen[n] = append(have, n), true
		}
	}
	sort.Slice(have, func(i, j int) bool { return raw[have[i]] < raw[have[j]] })
	out := map[string]float64{}
	for i, n := range have {
		out[n] = float64(i+1) / float64(len(have))
	}
	return out
}

// variantSuffix: libreoffice-fresh, yt-dlp-light and ffmpeg_6 are variants of
// one program. The same rule lives in gennix (internal/pkgindex).
var variantSuffix = regexp.MustCompile(`(-unwrapped|-bin|-light|-lite|-fresh|-still|-qt[0-9]*|-gtk[0-9]*|-headless|-minimal|-full|-wayland|-x11|-beta|-nightly|-canary|-dev|-git|-ng|-esr|-with-plugins|-small|-mobile|_[0-9_]+|-[0-9][0-9.]*|[0-9]+)$`)

func family(name string) string {
	n := strings.ToLower(name)
	for {
		m := variantSuffix.ReplaceAllString(n, "")
		if m == n || m == "" {
			return n
		}
		n = m
	}
}

// score: the strongest source counts; Debian popcon is discounted because
// desktop metapackages install many apps by default (nobody chose them).
func scores(progs []program, pop, brew, fh map[string]float64) map[string]int {
	var names []string
	for _, p := range progs {
		names = append(names, p.Pname)
	}
	pp, bp, fp := percentiles(names, pop), percentiles(names, brew), percentiles(names, fh)
	out := map[string]int{}
	for _, p := range progs {
		s := math.Max(fp[p.Pname], math.Max(bp[p.Pname], 0.8*pp[p.Pname]))
		if s > 0 {
			out[p.Attr] = int(math.Round(100 * s))
		}
	}
	return out
}

// firstURL: meta.homepage is a string or a list of strings.
func firstURL(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		return list[0]
	}
	return ""
}

// loadBrewHomes maps Homebrew formula and cask names to their homepages.
func loadBrewHomes(dir string) map[string]string {
	out := map[string]string{}
	for _, file := range []string{"brew-formula-info.json", "brew-cask-info.json"} {
		b, _ := os.ReadFile(filepath.Join(dir, file))
		var list []struct {
			Name     string `json:"name"`
			Token    string `json:"token"`
			Homepage string `json:"homepage"`
		}
		json.Unmarshal(b, &list)
		for _, e := range list {
			n := e.Name
			if e.Token != "" {
				n = e.Token
			}
			if _, ok := out[n]; !ok {
				out[n] = e.Homepage
			}
		}
	}
	return out
}

// site reduces a homepage to what identifies a project: the host without
// www., plus the owner for code hosts (github.com/owner).
func site(u string) string {
	u = strings.ToLower(strings.TrimSpace(u))
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	u = strings.TrimPrefix(u, "www.")
	parts := strings.Split(strings.TrimRight(u, "/"), "/")
	host := parts[0]
	switch host {
	case "github.com", "gitlab.com", "codeberg.org", "sr.ht", "git.sr.ht", "sourceforge.net", "invent.kde.org", "gitlab.gnome.org":
		if len(parts) > 1 {
			return host + "/" + parts[1]
		}
	}
	return host
}

// refreshChoices downloads the value lists gennix ships: glibc's supported
// locales (the system itself only has the locales it built).
func refreshChoices(dir string) error {
	tmp := filepath.Join(os.TempDir(), "glibc-SUPPORTED")
	if err := get("https://sourceware.org/git/?p=glibc.git;a=blob_plain;f=localedata/SUPPORTED;hb=HEAD", tmp); err != nil {
		return err
	}
	defer os.Remove(tmp)
	b, err := os.ReadFile(tmp)
	if err != nil {
		return err
	}
	re := regexp.MustCompile(`(?m)^([A-Za-z_@.0-9-]+/[A-Za-z0-9-]+)`)
	var out strings.Builder
	fmt.Fprintf(&out, "# glibc's supported locales (localedata/SUPPORTED, %s); refresh: tools/catalog choices\n", time.Now().UTC().Format("2006-01-02"))
	n := 0
	for _, m := range re.FindAllStringSubmatch(string(b), -1) {
		out.WriteString(m[1] + "\n")
		n++
	}
	if n < 300 {
		return fmt.Errorf("only %d locales found; not replacing the list", n)
	}
	fmt.Fprintf(os.Stderr, "locales: %d\n", n)
	return os.WriteFile(filepath.Join(dir, "locales.txt"), []byte(out.String()), 0o644)
}
