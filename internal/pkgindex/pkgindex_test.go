package pkgindex

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestCutShort: a cache cut short is noticed (and fetched again); one from an
// older gennix, without the marks, is still read.
func TestCutShort(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Cleanup(builds.Wait) // the background index writes into the folder
	path, _ := CachePath("test")
	os.MkdirAll(filepath.Dir(path), 0o755)
	full := headMark + "\na\t1\tA\t\nb\t2\tB\t\n" + endMark + "\t2\n"
	for name, tc := range map[string]struct {
		text string
		ok   bool
		n    int
	}{
		"complete":  {full, true, 2},
		"cut short": {full[:len(full)-len(endMark)-4], false, 0},
		"old":       {"a\t1\tA\t\nb\t2\tB\t\n", true, 2},
		"wrong n":   {headMark + "\na\t1\tA\t\n" + endMark + "\t2\n", false, 0},
	} {
		os.WriteFile(path, []byte(tc.text), 0o644)
		ix, err := Load("test")
		if tc.ok && (err != nil || len(ix.Pkgs) != tc.n) {
			t.Errorf("%s: %v", name, err)
		}
		if !tc.ok && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: must be fetched again, got %v", name, err)
		}
	}
}
