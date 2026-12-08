package nixsrc

import (
	"testing"

	"gennix/internal/nixexpr"
)

func TestInert(t *testing.T) {
	for _, ok := range []string{`"text"`, `''
  block
''`, "[ 1 (-2) true null ]", `{ a = "b"; "c d" = [ pkgs.hello pkgs."x y" ]; }`, "pkgs.python3Packages.numpy",
		nixexpr.Value("${builtins.currentTime}"), nixexpr.Value(nixexpr.Pkg("${x}"))} {
		if err := Inert(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{`"${x}"`, "x '''${builtins.currentTime}''", `''
  x '''${builtins.currentTime}
''`, "builtins.currentTime", "import ./x.nix", "./x", "<nixpkgs>", "let a = 1; in a",
		"with pkgs; hello", "x: x", `pkgs.${"a"}`, "lib.mkForce true", "if true then 1 else 2"} {
		if err := Inert(bad); err == nil {
			t.Errorf("%s passed as data", bad)
		}
	}
}
