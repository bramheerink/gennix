package pkgindex

import (
	"regexp"
	"testing"
)

// TestStem: the fast stem gives what the regular expression gave.
func TestStem(t *testing.T) {
	re := regexp.MustCompile(`(ing|er|ers|or|ors|s)$`)
	for _, w := range []string{"players", "editors", "editing", "editor", "user", "users", "bus", "firefox", "process", "ers", "monitor", "monitors", "string", "rings", "computer"} {
		if got, want := stem(w), re.ReplaceAllString(w, ""); got != want {
			t.Errorf("%s: %q, want %q", w, got, want)
		}
	}
}
