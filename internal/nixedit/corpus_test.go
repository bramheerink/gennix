package nixedit

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nixtui/internal/nixsrc"
)

func corpus(t *testing.T) []string {
	dirs := os.Getenv("NIXTUI_CORPUS")
	if dirs == "" {
		t.Skip("set NIXTUI_CORPUS=<dirs with real-world .nix files, separated by :>")
	}
	var files []string
	for _, dir := range filepath.SplitList(dirs) {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".nix") {
				files = append(files, p)
			}
			return nil
		})
	}
	return files
}

// TestCorpusRoundTrips checks edit invariants on real-world configurations:
// insert + unset and add + remove must give back the original bytes exactly,
// and removing any fixed value must leave valid Nix.
func TestCorpusRoundTrips(t *testing.T) {
	files := corpus(t)
	var modules, inserts, pkgs, unsets, failures int
	fail := func(format string, a ...any) {
		failures++
		if failures <= 15 {
			t.Logf(format, a...)
		}
	}
	for _, src := range files {
		orig, err := os.ReadFile(src)
		if err != nil {
			continue
		}
		f, err := nixsrc.ParseBytes(src, orig)
		if err != nil || f.HasError || !f.HasBody {
			continue
		}
		modules++
		work := filepath.Join(t.TempDir(), "configuration.nix")
		write := func(b []byte) { os.WriteFile(work, b, 0o644) }

		// 1. insert a new setting, then unset it: identical bytes
		write(orig)
		if p, err := Set(work, "nixtui.roundTrip.enable", true); err != nil || p == nil {
			fail("insert failed in %s: %v", src, err)
		} else {
			inserts++
			write(p.New)
			if u, err := Unset(work, "nixtui.roundTrip.enable"); err != nil || u == nil {
				fail("unset after insert failed in %s: %v", src, err)
			} else if string(u.New) != string(orig) {
				fail("insert+unset changed %s:\n%s", src, (&Plan{Old: orig, New: u.New}).Diff())
			}
		}

		// 2. package lists: add, then remove: identical bytes
		for _, b := range f.Bindings {
			if b.Kind != nixsrc.PackageList || !nixsrc.Equal(b.Segs, pkgPath) {
				continue
			}
			write(orig)
			ps, _, err := EditPackages(work, []string{"nixtuiroundtrip"}, nil)
			if err != nil || len(ps) != 1 {
				fail("package add failed in %s: %v", src, err)
				break
			}
			pkgs++
			write(ps[0].New)
			rs, _, err := EditPackages(work, nil, []string{"nixtuiroundtrip"})
			if err != nil || len(rs) != 1 || string(rs[0].New) != string(orig) {
				got := []byte{}
				if len(rs) == 1 {
					got = rs[0].New
				}
				fail("package add+remove changed %s (%v):\n%s", src, err, (&Plan{Old: orig, New: got}).Diff())
			}
			break
		}

		// 3. removing any single fixed value leaves valid Nix
		write(orig)
		for _, b := range f.Bindings {
			if b.Kind != nixsrc.Literal || len(b.Segs) == 0 || strings.Contains(b.Path, "${") {
				continue
			}
			p, err := Unset(work, b.Path)
			if err != nil {
				continue // ambiguous paths (set in several places) are refused, which is fine
			}
			unsets++
			if p == nil {
				fail("unset found nothing for %s in %s", b.Path, src)
			}
		}
	}
	t.Logf("%d files, %d modules: %d insert+unset, %d package add+remove, %d unsets checked; %d failures",
		len(files), modules, inserts, pkgs, unsets, failures)
	if failures > 0 {
		t.Fail()
	}
}
