package nixexpr

import (
	"encoding/json"
	"os/exec"
	"reflect"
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
