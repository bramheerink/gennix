package remote

import (
	"os/exec"
	"testing"
)

func TestParse(t *testing.T) {
	ok := map[string]Target{
		"root@nuc":          "root@nuc",
		"nuc":               "root@nuc",
		"192.168.1.20":      "root@192.168.1.20",
		"root@[fd7a::1]":    "root@[fd7a::1]",
		"root@nuc.tail-net": "root@nuc.tail-net",
		"local":             "",
		"":                  "",
	}
	for in, want := range ok {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"aph@nuc", "root@-oProxyCommand=x", "root@nuc;rm", "root@nuc host", "-oX@nuc", "root@"} {
		if got, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) = %q, want an error", bad, got)
		}
	}
	if h := Target("root@[fd7a::1]").Host(); h != "fd7a::1" {
		t.Errorf("Host = %q", h)
	}
}

// Quote must give the remote shell back exactly the same word.
func TestQuote(t *testing.T) {
	for _, s := range []string{"plain", "it's", `a "b" $c`, "line\nbreak", "'", "''", `\'`, ""} {
		out, err := exec.Command("bash", "-c", "printf %s "+Quote(s)).Output()
		if err != nil || string(out) != s {
			t.Errorf("Quote(%q) gave %q, %v", s, out, err)
		}
	}
}
