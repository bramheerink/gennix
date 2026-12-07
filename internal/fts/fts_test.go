package fts

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestIndex(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.fts")
	docs := []string{"firefox web browser", "thunderbird mail client", "video editor kdenlive", "vi"}
	if err := Build(p, "v1", docs); err != nil {
		t.Fatal(err)
	}
	if _, ok := Open(p, "v2"); ok {
		t.Fatal("an index built from something else must not be used")
	}
	x, ok := Open(p, "v1")
	if !ok {
		t.Fatal("cannot open")
	}
	defer x.Close()
	ids, err := x.Any([]string{"efo", "mail"})
	if err != nil || !slices.Equal(ids, []int{0, 1}) {
		t.Fatalf("got %v %v", ids, err)
	}
	if ids, _ := x.Any([]string{`edi"tor`}); len(ids) != 0 {
		t.Fatal("quotes in a query are text")
	}
}
