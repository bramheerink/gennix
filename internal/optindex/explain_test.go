package optindex

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"gennix/internal/nixsrc"
	"gennix/texts"
)

// TestExplanations is the quality gate for the hand-written explanations:
// every one must be about a real option, point to real options, show valid
// Nix, and read like an explanation rather than filler.
func TestExplanations(t *testing.T) {
	ex := written()
	// the option catalogue is needed to check names; it is cached after the
	// first gennix run (set GENNIX_CHANNEL to pick another than nixos-26.11)
	channel := os.Getenv("GENNIX_CHANNEL")
	if channel == "" {
		channel = "nixos-26.11"
	}
	ix, err := Load(channel)
	if err != nil {
		t.Logf("no cached catalogue (%v): names are not checked", err)
	}
	filler := []string{"this option allows you to", "this option lets you", "seamless", "powerful", "cutting-edge"}
	for name, e := range ex {
		words := len(strings.Fields(e.Text))
		if words < 30 || words > 140 {
			t.Errorf("%s: %d words (want 30-140)", name, words)
		}
		low := strings.ToLower(e.Text)
		for _, f := range filler {
			if strings.Contains(low, f) {
				t.Errorf("%s: filler %q", name, f)
			}
		}
		if e.Example == "" {
			t.Errorf("%s: no example", name)
		} else {
			src := "{ config, pkgs, lib, ... }: { " + strings.Trim(e.Example, "`") + " }"
			if f, err := nixsrc.ParseBytes("example.nix", []byte(src)); err != nil || f.HasError {
				t.Errorf("%s: example is not valid Nix: %s", name, e.Example)
			}
		}
		if ix == nil {
			continue
		}
		if _, ok := ix.Lookup(name); !ok {
			t.Errorf("%s: not an option in %s", name, channel)
		}
		for _, l := range regexp.MustCompile(`\]\(option:([^)\s]+)\)`).FindAllStringSubmatch(e.Text, -1) {
			if _, ok := ix.Lookup(l[1]); !ok {
				t.Errorf("%s: link to %q, which is not an option", name, l[1])
			}
		}
		for _, r := range e.Related {
			// a real option, or a setting below a freeform one (nixpkgs.config.allowUnfree)
			_, ok := ix.Lookup(r)
			if !ok {
				_, ok = ix.LookupParent(r)
			}
			if !ok {
				t.Errorf("%s: related %q is not an option", name, r)
			}
		}
	}
	t.Logf("%d explanations checked", len(ex))
}

// TestHelpLinks: a link from a help text (texts/*/ui) leads to a real option.
func TestHelpLinks(t *testing.T) {
	channel := os.Getenv("GENNIX_CHANNEL")
	if channel == "" {
		channel = "nixos-26.11"
	}
	ix, err := Load(channel)
	if err != nil {
		t.Skipf("no cached catalogue: %v", err)
	}
	re := regexp.MustCompile(`\]\(option:([^)\s]+)\)`)
	n := 0
	for _, l := range texts.Langs() {
		for _, d := range texts.In(l, "ui") {
			for _, m := range re.FindAllStringSubmatch(d.Body, -1) {
				n++
				if _, ok := ix.Lookup(m[1]); !ok {
					t.Errorf("%s: link to %q, which is not an option", d.File, m[1])
				}
			}
		}
	}
	if n == 0 {
		t.Error("no links checked")
	}
}
