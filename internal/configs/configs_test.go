package configs

import (
	"os"
	"path/filepath"
	"testing"

	"gennix/internal/workspace"
)

// TestUnreviewedFailsClosed: an adopted configuration stays unreviewed when
// the state file is gone (a synced or copied store), and allowing it removes
// the mark as a saved version (review I2).
func TestUnreviewedFailsClosed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GENNIX_HOME", home)
	src := filepath.Join(t.TempDir(), "theirs")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "configuration.nix"), []byte("{ ... }: { }\n"), 0o644)
	s := Open()
	c, err := s.NewFromSource("adopted", src, "configuration.nix", "", "adopted from them", "github:them/config")
	if err != nil {
		t.Fatal(err)
	}
	if c.Untrusted == "" {
		t.Fatal("must be unreviewed")
	}
	os.Remove(filepath.Join(home, ".gennix.json")) // state lost
	c, err = Open().Get("adopted")
	if err != nil || c.Untrusted != "github:them/config" {
		t.Fatalf("without its state it must still be unreviewed: %+v %v", c, err)
	}
	if err := Open().SetUntrusted("adopted", ""); err != nil {
		t.Fatal(err)
	}
	c, _ = Open().Get("adopted")
	if c.Untrusted != "" {
		t.Fatal("allowed now")
	}
	if err := workspace.Clean(c.Dir); err != nil {
		t.Fatalf("allowing it must be a saved version: %v", err)
	}
}

// TestUndoKeepsUnreviewed: going back in history never removes the mark
// (the very first version of an adopted configuration has no mark yet).
func TestUndoKeepsUnreviewed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GENNIX_HOME", home)
	src := filepath.Join(t.TempDir(), "theirs")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "configuration.nix"), []byte("{ ... }: { }\n"), 0o644)
	c, err := Open().NewFromSource("adopted", src, "configuration.nix", "", "adopted from them", "them")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		workspace.Undo(c.Dir, "")
	}
	vs, _ := workspace.History(c.Dir, 10)
	workspace.Restore(c.Dir, vs[len(vs)-1].ID, "")
	if c, _ = Open().Get("adopted"); c.Untrusted == "" {
		t.Fatal("undo or restore made an unreviewed configuration trusted")
	}
}

// TestUnreviewedNotIgnored: the adopted repository's own .gitignore cannot
// keep the not-reviewed mark out of the history (security audit).
func TestUnreviewedNotIgnored(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GENNIX_HOME", home)
	src := filepath.Join(t.TempDir(), "theirs")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "configuration.nix"), []byte("{ ... }: { }\n"), 0o644)
	os.WriteFile(filepath.Join(src, ".gitignore"), []byte(".gennix-unreviewed\n.gennix-*"), 0o644)
	c, err := Open().NewFromSource("adopted", src, "configuration.nix", "", "adopted from them", "github:them/config")
	if err != nil {
		t.Fatal(err)
	}
	// the mark must be a recorded file: gone from disk, discard brings it back
	mark := filepath.Join(c.Dir, UnreviewedFile)
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspace.Discard(c.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatal("the not-reviewed mark was not recorded: their .gitignore hid it")
	}
}
