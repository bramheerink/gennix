package nixedit

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"gennix/internal/nixsrc"
)

var update = flag.Bool("update", false, "rewrite the expected.nix files")

type op struct {
	Op     string   `json:"op"` // set | unset | pkgs
	Option string   `json:"option"`
	Value  any      `json:"value"`
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// TestGolden applies op.json to input.nix in every testdata/edit/<case> and
// compares the result with expected.nix. Run with -update to regenerate, then
// review the diff by hand.
func TestGolden(t *testing.T) {
	cases, _ := filepath.Glob("testdata/edit/*")
	for _, dir := range cases {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			input, err := os.ReadFile(filepath.Join(dir, "input.nix"))
			if err != nil {
				t.Fatal(err)
			}
			var o op
			raw, _ := os.ReadFile(filepath.Join(dir, "op.json"))
			if err := json.Unmarshal(raw, &o); err != nil {
				t.Fatal(err)
			}
			work := filepath.Join(t.TempDir(), "configuration.nix")
			os.WriteFile(work, input, 0o644)

			var plans []*Plan
			switch o.Op {
			case "set":
				p, err := Set(work, o.Option, o.Value)
				if err != nil {
					t.Fatal(err)
				}
				plans = append(plans, p)
			case "unset":
				p, err := Unset(work, o.Option)
				if err != nil {
					t.Fatal(err)
				}
				plans = append(plans, p)
			case "pkgs":
				ps, _, err := EditPackages(work, o.Add, o.Remove)
				if err != nil {
					t.Fatal(err)
				}
				plans = ps
			}
			got := input
			for _, p := range plans {
				if p != nil {
					got = p.New
				}
			}

			// invariant: every result parses without errors
			if f, err := nixsrc.ParseBytes(work, got); err != nil || f.HasError {
				t.Fatalf("result does not parse:\n%s", got)
			}

			want := filepath.Join(dir, "expected.nix")
			if *update {
				os.WriteFile(want, got, 0o644)
				return
			}
			exp, err := os.ReadFile(want)
			if err != nil {
				t.Fatalf("no expected.nix (run with -update): %v", err)
			}
			if string(exp) != string(got) {
				t.Errorf("result differs from expected.nix\n--- got:\n%s\n--- want:\n%s", got, exp)
			}
		})
	}
}
