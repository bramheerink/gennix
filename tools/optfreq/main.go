// optfreq ranks NixOS options by how often real configurations set them. It
// is a development tool: it decides which options get a hand-written
// explanation (internal/optindex/explain.json).
//
//	go run ./tools/optfreq <channel> <dir>... > ranking.tsv
//	go run ./tools/optfreq -dump <channel> < names.txt > facts.jsonl
//
// -dump resolves option names (one per line) against the catalogue and prints
// what is known about each as JSON lines: the input for writing explanations.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "-dump" {
		dump(os.Args[2])
		return
	}
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: optfreq <channel> <dir>...")
		os.Exit(2)
	}
	ix, err := optindex.Ensure(context.Background(), os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	count := map[string]map[string]bool{} // option -> repos that set it
	for _, dir := range os.Args[2:] {
		repo := filepath.Base(dir)
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".nix") {
				return nil
			}
			f, err := nixsrc.Parse(p)
			if err != nil {
				return nil
			}
			for _, b := range f.Bindings {
				name := strings.Join(b.Segs, ".")
				// the binding itself, or the option it belongs to (a value
				// below an attribute-set option)
				for n := len(b.Segs); n >= 2; n-- {
					cand := strings.Join(b.Segs[:n], ".")
					if o, ok := ix.Lookup(cand); ok {
						name = o.Name
						if count[name] == nil {
							count[name] = map[string]bool{}
						}
						count[name][repo+"/"+p] = true
						break
					}
				}
			}
			return nil
		})
	}
	type row struct {
		name  string
		files int
	}
	var rows []row
	for n, files := range count {
		rows = append(rows, row{n, len(files)})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].files != rows[j].files {
			return rows[i].files > rows[j].files
		}
		return rows[i].name < rows[j].name
	})
	for _, r := range rows {
		fmt.Printf("%d\t%s\n", r.files, r.name)
	}
}

func dump(channel string) {
	ix, err := optindex.Ensure(context.Background(), channel)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	seen := map[string]bool{}
	in, _ := io.ReadAll(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for _, name := range strings.Fields(string(in)) {
		o, ok := ix.Lookup(name)
		if !ok || seen[o.Name] || o.ReadOnly {
			continue
		}
		seen[o.Name] = true
		enc.Encode(map[string]any{
			"name": o.Name, "type": o.Type, "default": o.Default, "description": o.Desc,
			"declared_in": o.Decl, "category": optindex.CategoryOf(o), "advanced": o.Advanced(),
		})
	}
}
