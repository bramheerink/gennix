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
		// an attribute path, never code: a segment that is not a plain name
		// is quoted (pkgs."foo bar"), so pkgs.${…} or pkgs.x; y can't happen
		segs := strings.Split(string(x), ".")
		for i, s := range segs {
			if !Ident(s) {
				segs[i] = Quote(s)
			}
		}
		return "pkgs." + strings.Join(segs, ".")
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

// Unquote reads a Nix string literal ("…" or ”…”) the way Nix does. It
// reports false for anything else, and for a string with ${…} in it: its
// value is only known when evaluating.
func Unquote(lit string) (string, bool) {
	lit = strings.TrimSpace(lit)
	switch {
	case len(lit) >= 2 && lit[0] == '"' && lit[len(lit)-1] == '"':
		return unquoteDouble(lit[1 : len(lit)-1])
	case len(lit) >= 4 && strings.HasPrefix(lit, "''") && strings.HasSuffix(lit, "''") && !strings.HasSuffix(lit[:len(lit)-2], "'"):
		// (a ' before the closing '' makes it the escape ''': not closed)
		return unquoteIndented(lit[2 : len(lit)-2])
	}
	return "", false
}

func unquoteDouble(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			return "", false // ends earlier: not one literal
		case c == '\\' && i+1 < len(s):
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default: // \\ \" \$ and any other character stand for themselves
				b.WriteByte(s[i])
			}
		case c == '\\':
			return "", false
		case c == '$' && i+1 < len(s) && s[i+1] == '$':
			b.WriteString("$$") // $${ is not an interpolation
			i++
		case c == '$' && i+1 < len(s) && s[i+1] == '{':
			return "", false
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), true
}

// unquoteIndented reads the inside of a ”…” string: escapes, then the
// common indentation removed and a first line holding only spaces dropped.
func unquoteIndented(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "'''"):
			b.WriteString("''")
			i += 2
		case strings.HasPrefix(s[i:], "''$"):
			b.WriteByte('$')
			i += 2
		case strings.HasPrefix(s[i:], "''\\") && i+3 < len(s):
			switch s[i+3] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(s[i+3])
			}
			i += 3
		case strings.HasPrefix(s[i:], "''"):
			return "", false // ends earlier
		case strings.HasPrefix(s[i:], "$$"):
			b.WriteString("$$")
			i++
		case strings.HasPrefix(s[i:], "${"):
			return "", false
		default:
			b.WriteByte(s[i])
		}
	}
	lines := strings.Split(b.String(), "\n")
	if strings.TrimLeft(lines[0], " ") == "" && len(lines) > 1 {
		lines = lines[1:]
	}
	ind := -1
	for _, l := range lines {
		if strings.TrimLeft(l, " ") == "" {
			continue
		}
		if n := len(l) - len(strings.TrimLeft(l, " ")); ind < 0 || n < ind {
			ind = n
		}
	}
	for i, l := range lines {
		if len(l) >= ind && ind > 0 {
			lines[i] = l[ind:]
		} else if strings.TrimLeft(l, " ") == "" {
			lines[i] = ""
		}
	}
	out := strings.Join(lines, "\n")
	// the last line holds only the closing indentation
	if k := strings.LastIndex(out, "\n"); k >= 0 && strings.TrimLeft(out[k+1:], " ") == "" {
		out = out[:k+1]
	}
	return out, true
}

// Pkg is a package of nixpkgs, written as pkgs.<attr> (code, not text).
type Pkg string
