package app

import "testing"

func TestCleanText(t *testing.T) {
	in := "users.users.eve\x1b[1A\x1b[2K hidden\n\x9b31m ok\tdone\x07\x1b]52;c;aGk=\x07"
	got := CleanText(in)
	for _, bad := range []rune{0x1b, 0x9b, 0x07} {
		for _, r := range got {
			if r == bad {
				t.Fatalf("control character %U left in %q", bad, got)
			}
		}
	}
	if CleanText("a\nb\tc é ✓") != "a\nb\tc é ✓" {
		t.Error("normal text, newlines and tabs stay")
	}
}
