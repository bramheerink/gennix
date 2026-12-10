package settings

import (
	"os"
	"strings"
	"testing"
)

func TestSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if !Load().ConfirmReadable {
		t.Fatal("asking is on by default")
	}
	if err := Set("confirm-readable", "off"); err != nil {
		t.Fatal(err)
	}
	if Load().ConfirmReadable {
		t.Fatal("off after set")
	}
	if Set("confirm-readable", "maybe") == nil || Set("nope", "on") == nil {
		t.Fatal("bad values and names are refused")
	}
	b, _ := os.ReadFile(Path())
	if !strings.Contains(string(b), "confirm-readable = off") || !strings.Contains(Show(), "off") {
		t.Fatalf("file: %s", b)
	}
}
