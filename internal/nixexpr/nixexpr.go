// Package nixexpr renders JSON values as Nix expressions.
package nixexpr

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_'-]*$`)

// keywords cannot be attribute names without quotes
var keywords = map[string]bool{"if": true, "then": true, "else": true, "assert": true, "with": true, "let": true, "in": true, "rec": true, "inherit": true, "or": true}

// Ident reports whether s can be written as an attribute name without quotes.
func Ident(s string) bool { return identRe.MatchString(s) && !keywords[s] }

// Value renders a JSON value (as decoded by encoding/json) as a Nix expression.
func Value(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		return Quote(x)
	case Pkg:
		return "pkgs." + string(x)
	case []any:
		if len(x) == 0 {
			return "[ ]"
		}
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = Value(e)
			// [ 1 -1 ] is a subtraction in Nix; a negative item needs parentheses
			if strings.HasPrefix(parts[i], "-") {
				parts[i] = "(" + parts[i] + ")"
			}
		}
		return "[ " + strings.Join(parts, " ") + " ]"
	case map[string]any:
		if len(x) == 0 {
			return "{ }"
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		b.WriteString("{ ")
		for _, k := range keys {
			name := k
			if !Ident(k) {
				name = Quote(k)
			}
			fmt.Fprintf(&b, "%s = %s; ", name, Value(x[k]))
		}
		b.WriteString("}")
		return b.String()
	default:
		return fmt.Sprintf("%v", x)
	}
}

// Quote renders s as a Nix string literal.
func Quote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "${", `\${`, "\n", `\n`, "\t", `\t`, "\r", `\r`)
	return `"` + r.Replace(s) + `"`
}

// Pkg is a package of nixpkgs, written as pkgs.<attr> (code, not text).
type Pkg string
