package nixexpr

import (
	"encoding/json"
	"math/rand"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

// TestRoundTrip: what gennix writes is valid Nix that means exactly the
// value it was given (Nix evaluates it back to the same JSON).
func TestRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("nix-instantiate"); err != nil {
		t.Skip("no nix-instantiate")
	}
	for _, v := range []any{
		[]any{1.0, -1.0, 2.5, -3.0},
		map[string]any{"if": true, "in": "x", "or": 1.0, "a-b": "c", "with space": "d", "1x": false},
		"no break space, tab\t, newline\n, quote \" and backslash \\ and ${not code}",
		"ends with $",
		map[string]any{"nested": map[string]any{"list": []any{"a", -5.0, nil}}},
	} {
		src := Value(v)
		out, err := exec.Command("nix-instantiate", "--eval", "--strict", "--json", "-E", src).CombinedOutput()
		if err != nil {
			t.Errorf("%s is not valid Nix: %s", src, out)
			continue
		}
		var back any
		json.Unmarshal(out, &back)
		want, _ := json.Marshal(v)
		var wantV any
		json.Unmarshal(want, &wantV)
		if !reflect.DeepEqual(back, wantV) {
			t.Errorf("%s means %s, want %s", src, out, want)
		}
	}
}

// nixString evaluates a Nix expression that should give a string.
func nixString(t *testing.T, expr string) (string, bool) {
	t.Helper()
	out, err := exec.Command("nix-instantiate", "--eval", "--strict", "--json", "-E", expr).Output()
	if err != nil {
		return "", false
	}
	var s string
	if json.Unmarshal(out, &s) != nil {
		return "", false
	}
	return s, true
}

// randomTexts: short strings made of the characters that matter to Nix
// strings, so every escape and its neighbours get tried.
func randomTexts(n int, alphabet []string) []string {
	r := rand.New(rand.NewSource(1))
	out := make([]string, n)
	for i := range out {
		var b strings.Builder
		for k := r.Intn(10); k >= 0; k-- {
			b.WriteString(alphabet[r.Intn(len(alphabet))])
		}
		out[i] = b.String()
	}
	return out
}

// TestQuoteFuzz: whatever the text, Quote gives a literal that Nix reads back
// as exactly that text (never as code), and Unquote agrees with Nix.
func TestQuoteFuzz(t *testing.T) {
	if _, err := exec.LookPath("nix-instantiate"); err != nil {
		t.Skip("no nix-instantiate")
	}
	texts := randomTexts(150, []string{"'", "''", "$", "{", "}", "${", "\\", `"`, "\n", " ", "a", "\t"})
	var list []string
	for _, s := range texts {
		list = append(list, Quote(s))
	}
	out, err := exec.Command("nix-instantiate", "--eval", "--strict", "--json", "-E", "[ "+strings.Join(list, " ")+" ]").CombinedOutput()
	if err != nil {
		t.Fatalf("not valid Nix: %s", out)
	}
	var back []string
	json.Unmarshal(out, &back)
	for i, s := range texts {
		if back[i] != s {
			t.Errorf("Quote(%q) = %s reads back as %q", s, list[i], back[i])
		}
		if u, ok := Unquote(list[i]); !ok || u != s {
			t.Errorf("Unquote(%s) = %q, %v; want %q", list[i], u, ok, s)
		}
	}
}

// TestUnquoteAgreesWithNix: on literals as people write them, Unquote either
// declines or gives what Nix gives.
func TestUnquoteAgreesWithNix(t *testing.T) {
	if _, err := exec.LookPath("nix-instantiate"); err != nil {
		t.Skip("no nix-instantiate")
	}
	cases := []string{`"a\$b"`, `"$${x}"`, `"a\qb"`, "''\n  x\n    y\n''", "''\n  a '''b ''${c} ''\\n\n''", "''  one line ''",
		"''\n\n  after blank\n  ''", "''\n  $${x}\n''", `"tab\tnl\n"`}
	for _, body := range randomTexts(80, []string{"'", "''", "'''", "''$", "$", "{", "}", "\\", "\n", "  ", "a"}) {
		cases = append(cases, "''"+body+"''", `"`+body+`"`)
	}
	for _, lit := range cases {
		u, ok := Unquote(lit)
		if !ok {
			continue
		}
		want, valid := nixString(t, lit)
		if !valid {
			t.Errorf("Unquote accepted %q, which Nix rejects", lit)
			continue
		}
		if u != want {
			t.Errorf("Unquote(%q) = %q, Nix says %q", lit, u, want)
		}
	}
}

// TestPkgIsNeverCode: a package name is an attribute path, whatever it holds.
func TestPkgIsNeverCode(t *testing.T) {
	for in, want := range map[string]string{"hello": "pkgs.hello", "python3Packages.numpy": "pkgs.python3Packages.numpy",
		"x; y": `pkgs."x; y"`, "${builtins.currentTime}": `pkgs."\${builtins"."currentTime}"`} {
		if got := Value(Pkg(in)); got != want {
			t.Errorf("Pkg(%q) = %s, want %s", in, got, want)
		}
	}
}
