package themes

import (
	"testing"

	"github.com/alecthomas/chroma/v2/styles"
)

// TestBuiltin: every built-in theme is complete, and its code style exists.
func TestBuiltin(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ids := List()
	if len(ids) < 5 || ids[0] != Default {
		t.Fatalf("themes: %v", ids)
	}
	for _, id := range ids {
		th, err := Load(id)
		if err != nil {
			t.Error(err)
			continue
		}
		for _, s := range th.Code {
			if _, ok := styles.Registry[s]; !ok {
				t.Errorf("%s: no Chroma style %q", id, s)
			}
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, bad := range []string{"accent #12", "accent: red", "wobble: #000000", "name: x"} {
		if _, err := Parse("x", []byte(bad)); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if _, err := Load("../etc/passwd"); err == nil {
		t.Error("a path is not a theme name")
	}
}

// TestOwnTheme: a theme in ~/.config/gennix/themes is listed and chosen.
func TestOwnTheme(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	t.Setenv("GENNIX_THEME", "")
	b, _ := builtin.ReadFile("nord.theme")
	if err := writeFile(d+"/gennix/themes/mine.theme", b); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, id := range List() {
		found = found || id == "mine"
	}
	if !found {
		t.Error("own theme not listed")
	}
	if err := Save("mine"); err != nil || Chosen() != "mine" {
		t.Errorf("choice not kept: %v %q", err, Chosen())
	}
}

func TestSetColorAndReset(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	th, err := Load(Default)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SetColor(th, "accent", "red"); err == nil {
		t.Error("a color must be #RRGGBB")
	}
	if _, err := SetColor(th, "accent", "#112233 #445566"); err != nil {
		t.Fatal(err)
	}
	if !Own(Default) {
		t.Fatal("the change is your own version of the theme")
	}
	if got, _ := Load(Default); got.Color["accent"] != [2]string{"#112233", "#445566"} || got.Color["red"] != th.Color["red"] {
		t.Fatalf("own version: %v", got.Color)
	}
	if err := Reset(Default); err != nil || Own(Default) {
		t.Fatalf("reset: %v", err)
	}
	if got, _ := Load(Default); got.Color["accent"] != th.Color["accent"] {
		t.Fatal("after a reset the built-in colors are back")
	}
}
