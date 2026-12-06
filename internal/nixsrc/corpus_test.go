package nixsrc

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// corpusFiles returns the .nix files under GENNIX_CORPUS (directories, separated by ":", with
// real-world configurations, e.g. cloned public nix-config repositories). The
// corpus tests are skipped when it is not set.
func corpusFiles(t *testing.T) []string {
	dirs := os.Getenv("GENNIX_CORPUS")
	if dirs == "" {
		t.Skip("set GENNIX_CORPUS=<dir with real-world .nix files>")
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

// TestCorpusParses checks that real-world configurations parse without errors.
func TestCorpusParses(t *testing.T) {
	files := corpusFiles(t)
	bad := 0
	for _, p := range files {
		f, err := Parse(p)
		if err != nil || f.HasError {
			bad++
			if bad <= 5 {
				t.Logf("syntax error: %s", p)
			}
		}
	}
	t.Logf("%d files, %d with syntax errors", len(files), bad)
	if bad > 0 {
		t.Errorf("%d of %d files did not parse", bad, len(files))
	}
}
