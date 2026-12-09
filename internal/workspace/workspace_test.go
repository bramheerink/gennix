package workspace

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gennix/internal/nixos"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, _ := os.ReadFile(p)
	return string(b)
}

// TestUndoRestore: undo and restore bring back the files of a version as a
// new version (so they can be undone too), and leave the "not reviewed"
// marker alone.
func TestUndoRestore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store := t.TempDir()
	if err := EnsureRepo(store); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(store, "c")
	os.MkdirAll(dir, 0o755)
	f := filepath.Join(dir, "configuration.nix")
	write(t, f, "v1")
	if err := Commit(dir, "one"); err != nil {
		t.Fatal(err)
	}
	write(t, f, "v2")
	if err := Commit(dir, "two"); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, UnreviewedFile)
	write(t, marker, "from somewhere")
	if err := Commit(dir, "mark"); err != nil {
		t.Fatal(err)
	}
	if _, err := Undo(dir, "configuration.nix"); err != nil {
		t.Fatal(err)
	}
	if read(t, f) != "v1" {
		t.Errorf("undo: %q, want v1", read(t, f))
	}
	if read(t, marker) != "from somewhere" {
		t.Error("undo must leave the marker alone")
	}
	vs, err := History(dir, 10)
	if err != nil || len(vs) < 3 || !strings.HasPrefix(vs[0].Message, "Undo") {
		t.Fatalf("undo must be recorded as a new version: %+v %v", vs, err)
	}
	var two string
	for _, v := range vs {
		if v.Message == "two" {
			two = v.ID
		}
	}
	if _, err := Restore(dir, two, "configuration.nix"); err != nil {
		t.Fatal(err)
	}
	if read(t, f) != "v2" || read(t, marker) != "from somewhere" {
		t.Errorf("restore: %q, marker %q", read(t, f), read(t, marker))
	}
	// a change that is not saved stops both: nothing is lost
	write(t, f, "unsaved")
	if _, err := Undo(dir, "configuration.nix"); err == nil || read(t, f) != "unsaved" {
		t.Errorf("undo must refuse while there are unsaved changes: %v", err)
	}
}

// TestBuildPath: Build returns the path nix-build printed last, the system
// it built, not whatever else it wrote.
func TestBuildPath(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	bin := t.TempDir()
	write(t, filepath.Join(bin, "nix-build"), "#!/bin/sh\necho 'these 2 derivations will be built:'\necho /nix/store/aaaa-nixos-system-x\n")
	os.Chmod(filepath.Join(bin, "nix-build"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	got, err := Build(context.Background(), nixos.Target{Kind: "channel", Config: "/x/configuration.nix"}, "r", io.Discard)
	if err != nil || got != "/nix/store/aaaa-nixos-system-x" {
		t.Errorf("got %q %v", got, err)
	}
	write(t, filepath.Join(bin, "nix-build"), "#!/bin/sh\necho done\n")
	if _, err := Build(context.Background(), nixos.Target{Kind: "channel", Config: "/x/configuration.nix"}, "r", io.Discard); err == nil {
		t.Error("output without a store path must be an error")
	}
}

// TestCommitFails: a version that cannot be recorded says so and leaves
// nothing staged, so putting the files back leaves no trace in the next one.
func TestCommitFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	t.Setenv("HOME", t.TempDir())
	store := t.TempDir()
	if err := EnsureRepo(store); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(store, "c")
	os.MkdirAll(dir, 0o755)
	f := filepath.Join(dir, "configuration.nix")
	write(t, f, "v1")
	if err := Commit(dir, "one"); err != nil {
		t.Fatal(err)
	}
	// the branch cannot move on: the commit is written, recording it fails
	heads := filepath.Join(store, ".git", "refs", "heads")
	refs, _ := os.ReadDir(heads)
	for _, r := range refs {
		os.Chmod(filepath.Join(heads, r.Name()), 0o444)
	}
	os.Chmod(heads, 0o555)
	defer os.Chmod(heads, 0o755)
	write(t, f, "v2")
	err := Commit(dir, "two")
	if err == nil || !strings.Contains(err.Error(), "recording the version failed") {
		t.Fatalf("want a failure, got %v", err)
	}
	// put back, as the caller does: nothing is left to record
	write(t, f, "v1")
	os.Chmod(heads, 0o755)
	for _, r := range refs {
		os.Chmod(filepath.Join(heads, r.Name()), 0o644)
	}
	if d, err := Dirty(dir); err != nil || len(d) != 0 {
		t.Errorf("after putting the file back: dirty %v %v", d, err)
	}
	if vs, _ := History(dir, 10); len(vs) != 1 {
		t.Errorf("history: %+v", vs)
	}
}
