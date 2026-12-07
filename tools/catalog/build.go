package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// The overlay is the only thing gennix ships from this pipeline: per program
// its family, kind, group, popularity score (0-100), search keywords and a
// short blurb. Everything else (names, versions, descriptions) comes from
// NixOS's own package list. Rows are tab-separated:
//
//	attr  family  kind  group  score  keyword|keyword|…  blurb

// flathubFits says whether a Flathub main category agrees with our group; if
// not, a Flathub app with the same name is another program (helm the
// synthesizer is not the Helm on Flathub).
func flathubFits(cat, group string) bool {
	if cat == "" {
		return true
	}
	ok := map[string][]string{
		"audiovideo":  {"Music & Audio", "Video"},
		"development": {"Development", "Terminal tools"},
		"education":   {"Science & Education"},
		"science":     {"Science & Education"},
		"game":        {"Games"},
		"graphics":    {"Graphics & Photos"},
		"network":     {"Internet & Browsers", "Chat & Communication", "Mail", "Files & Sync", "Security & Privacy"},
		"office":      {"Office & Writing", "Mail"},
		"system":      {"System & Hardware", "Security & Privacy", "Desktop", "Files & Sync", "Terminal tools"},
	}[cat]
	return ok == nil || contains(ok, group) // utility and the like fit anything
}

func build(dataDir, labelsPath, outPath, todoPath string) error {
	progs, err := loadPrograms(dataDir)
	if err != nil {
		return fmt.Errorf("packages: %w", err)
	}
	labels := map[string]label{}
	if b, err := os.ReadFile(labelsPath); err == nil {
		if err := json.Unmarshal(b, &labels); err != nil {
			return fmt.Errorf("%s: %w", labelsPath, err)
		}
	}
	pop, brew := loadPopcon(dataDir), loadBrew(dataDir)
	// Homebrew numbers count only when the homepages agree: a same-named
	// program on Homebrew is often something else
	brewHome := loadBrewHomes(dataDir)
	brewOK := map[string]float64{}
	brewDropped := 0
	for _, p := range progs {
		n := brew[p.Pname]
		if n == 0 {
			continue
		}
		if h := brewHome[p.Pname]; h != "" && p.Homepage != "" && site(h) != site(p.Homepage) {
			brewDropped++
			continue
		}
		brewOK[p.Pname] = n
	}
	brew = brewOK
	fhInstalls, fhCat := loadFlathub(dataDir)
	// drop Flathub numbers that belong to another program with the same name
	fh := map[string]float64{}
	collisions := 0
	for _, p := range progs {
		n := fhInstalls[p.Pname]
		if n == 0 {
			continue
		}
		if l, ok := labels[p.Attr]; ok && !flathubFits(fhCat[p.Pname], l.Group) {
			collisions++
			continue
		}
		fh[p.Pname] = n
	}
	score := scores(progs, pop, brew, fh)

	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	w := bufio.NewWriter(z)
	fmt.Fprintf(w, "# gennix catalogue overlay, built %s from Debian popcon, Homebrew, Flathub and labels by Claude Haiku\n", time.Now().UTC().Format("2006-01-02"))
	rows, todo := 0, []program{}
	for _, p := range progs {
		l, labelled := labels[p.Attr]
		s := score[p.Attr]
		if !labelled {
			if s > 0 {
				todo = append(todo, p)
			}
			if s == 0 {
				continue
			}
		}
		clean := func(x string) string { return strings.NewReplacer("\t", " ", "\n", " ", "|", "/").Replace(x) }
		var kws []string
		for _, k := range l.Keywords {
			kws = append(kws, clean(strings.ToLower(k)))
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%s\t%s\n", p.Attr, family(p.Pname), l.Kind, l.Group, s, strings.Join(kws, "|"), clean(l.Blurb))
		rows++
	}
	w.Flush()
	z.Close()
	f.Close()
	st, _ := os.Stat(outPath)
	fmt.Fprintf(os.Stderr, "overlay: %d programs (%d labelled), %d KB; %d Flathub and %d Homebrew name collisions ignored; %d popular programs without a label\n",
		rows, len(labels), st.Size()/1024, collisions, brewDropped, len(todo))

	// what to label next: the most popular first
	sort.Slice(todo, func(i, j int) bool { return score[todo[i].Attr] > score[todo[j].Attr] })
	tf, err := os.Create(todoPath)
	if err != nil {
		return err
	}
	defer tf.Close()
	enc := json.NewEncoder(tf)
	for _, p := range todo {
		enc.Encode(item{Attr: p.Attr, Pname: p.Pname, Description: p.Desc})
	}
	return nil
}
