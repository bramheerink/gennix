package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// TestEdits: unsaved files with what kind of change and how many lines.
func TestEdits(t *testing.T) {
	root := t.TempDir()
	if err := EnsureRepo(root); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "configuration.nix"), []byte("a\nb\nc\n"), 0o644)
	os.WriteFile(filepath.Join(src, "old.nix"), []byte("x\ny\n"), 0o644)
	dir := filepath.Join(root, "c")
	if _, _, err := Init(src, dir, "start", false); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "configuration.nix"), []byte("a\nB\nc\nd\n"), 0o644)
	os.Remove(filepath.Join(dir, "old.nix"))
	os.WriteFile(filepath.Join(dir, "new.nix"), []byte("n\n"), 0o644)
	es, err := Edits(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"configuration.nix": "configuration.nix (+2 −1)", "old.nix": "old.nix (deleted, 2 lines)", "new.nix": "new.nix (new, 1 line)"}
	if len(es) != len(want) {
		t.Fatalf("edits: %v", es)
	}
	for _, e := range es {
		if e.String() != want[e.Path] {
			t.Errorf("%s: %q, want %q", e.Path, e.String(), want[e.Path])
		}
	}
}
