package optindex

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"gennix/internal/nixexpr"
)

// Validate checks a value against the option's type from the catalogue, so a
// user hears about a mistake while typing instead of after an evaluation. The
// real check is the evaluation (nixos.Check); this one only rejects what is
// certainly wrong. It reads the type's description as NixOS writes it
// ("null or (list of 16 bit unsigned integer; between 0 and 65535 (both
// inclusive))") and accepts any part it does not understand.
func (o Option) Validate(v any) error {
	if o.ReadOnly {
		return fmt.Errorf("%s is read-only in NixOS", o.Name)
	}
	if b, ok := BlockOf(o.Name); ok && !b.Allows(o.Name, v) {
		return fmt.Errorf("%s", b.Explain())
	}
	if err := checkType(o.Type, v); err != nil {
		return fmt.Errorf("%s %s", o.Name, err)
	}
	return nil
}

// checkType returns an error only when v certainly does not have type t.
// Errors read after the option's name: "… must be between 0 and 65535".
func checkType(t string, v any) error {
	t = unwrap(strings.TrimSpace(t))
	if t == "" || strings.HasSuffix(t, "convertible to it") {
		return nil // coerced from another type: leave it to NixOS
	}
	alts, ok := splitOr(t)
	if !ok {
		return nil
	}
	if len(alts) > 1 {
		return checkUnion(t, alts, v)
	}
	if strings.HasPrefix(t, "one of ") {
		return checkOneOf(t, v)
	}
	// null reaches the cases below as a wrong value ("expects boolean, got
	// null"); a type this does not know accepts it
	switch {
	case strings.HasPrefix(t, "non-empty "):
		inner := strings.TrimPrefix(t, "non-empty ")
		if s, ok := v.(string); ok && s == "" {
			return fmt.Errorf("cannot be empty")
		}
		if l, ok := v.([]any); ok && len(l) == 0 {
			return fmt.Errorf("needs at least one item")
		}
		return checkType(inner, v)
	case strings.HasPrefix(t, "list of "):
		l, ok := v.([]any)
		if !ok {
			return expects(t, v)
		}
		for i, x := range l {
			if err := checkType(strings.TrimPrefix(t, "list of "), x); err != nil {
				return fmt.Errorf("item %d (%s): %s", i+1, nixexpr.Value(x), err)
			}
		}
	case strings.HasPrefix(t, "attribute set of "):
		m, ok := v.(map[string]any)
		if !ok {
			return expects(t, v)
		}
		for k, x := range m {
			if err := checkType(strings.TrimPrefix(t, "attribute set of "), x); err != nil {
				return fmt.Errorf("%s: %s", k, err)
			}
		}
	case t == "boolean":
		if _, ok := v.(bool); !ok {
			return expects(t, v)
		}
	case intType.MatchString(t):
		return checkNumber(t, v, true)
	case floatType.MatchString(t):
		return checkNumber(t, v, false)
	case strings.HasPrefix(t, "string matching the pattern "):
		s, ok := v.(string)
		if !ok {
			return expects(t, v)
		}
		pat := strings.TrimPrefix(t, "string matching the pattern ")
		if re := posixRegexp(pat); re != nil && !re.MatchString(s) {
			return fmt.Errorf("must match the pattern %s; %q does not", pat, s)
		}
	case strings.HasPrefix(t, "absolute path"):
		s, ok := v.(string)
		if !ok {
			return expects(t, v)
		}
		if !strings.HasPrefix(s, "/") {
			return fmt.Errorf("must be an absolute path, starting with / (got %q)", s)
		}
		if strings.Contains(t, "not in the Nix store") && strings.HasPrefix(s, "/nix/store/") {
			return fmt.Errorf("must be a path outside the Nix store (/nix/store is readable by everyone)")
		}
	case t == "string without spaces":
		s, ok := v.(string)
		if !ok {
			return expects(t, v)
		}
		if strings.ContainsAny(s, " \t") {
			return fmt.Errorf("cannot contain spaces (e.g. America/New_York, not \"New York\")")
		}
	case t == "string" || t == "non-empty string" || strings.HasPrefix(t, "strings concatenated"):
		if _, ok := v.(string); !ok {
			return expects(t, v)
		}
	}
	return nil
}

func expects(t string, v any) error {
	if v == nil {
		return fmt.Errorf("cannot be empty (null); type: %s", t)
	}
	return fmt.Errorf("expects %s, got %s", t, nixexpr.Value(v))
}

// checkUnion accepts v when any alternative may accept it.
func checkUnion(t string, alts []string, v any) error {
	var first error
	for _, a := range alts {
		if a == "null" {
			if v == nil {
				return nil
			}
			continue
		}
		err := checkType(a, v)
		if err == nil {
			return nil
		}
		if first == nil {
			first = err
		}
	}
	if len(alts) == 2 && alts[0] == "null" {
		return first // "null or X": X's own, more precise message
	}
	if v == nil {
		return fmt.Errorf("cannot be empty (null); type: %s", t)
	}
	return expects(t, v)
}

func checkOneOf(t string, v any) error {
	list := strings.TrimPrefix(t, "one of ")
	got := nixexpr.Value(v)
	if v == nil {
		got = "<null>" // how NixOS names null among the choices
	}
	for _, a := range strings.Split(list, ", ") {
		if a == got {
			return nil
		}
	}
	return fmt.Errorf("must be one of: %s", list)
}

var (
	between = regexp.MustCompile(`between (-?\d+) and (-?\d+)`)
	meaning = regexp.MustCompile(`meaning (>=|>|!=)0`)
	// the number types NixOS names (lib.types.ints.*, lib.types.float, …)
	intType   = regexp.MustCompile(`^(\d+ bit )?((signed|unsigned|positive|nonnegative|nonzero|nonzero signed) )?integer( between|;|,|$)`)
	floatType = regexp.MustCompile(`^((positive|nonnegative) )?floating point number(,|$)`)
)

// checkNumber checks integers ("16 bit unsigned integer; between 0 and
// 65535 (both inclusive)", "positive integer, meaning >0", …) and floating
// point numbers.
func checkNumber(t string, v any, whole bool) error {
	f, ok := v.(float64)
	if !ok {
		return expects(t, v)
	}
	if whole && f != float64(int64(f)) {
		return fmt.Errorf("must be a whole number, not %v", f)
	}
	if m := between.FindStringSubmatch(t); m != nil {
		lo, _ := strconv.ParseFloat(m[1], 64)
		hi, _ := strconv.ParseFloat(m[2], 64)
		if f < lo || f > hi {
			return fmt.Errorf("must be between %s and %s, not %v", m[1], m[2], f)
		}
		return nil
	}
	op := ""
	if m := meaning.FindStringSubmatch(t); m != nil {
		op = m[1]
	} else {
		switch {
		case strings.HasPrefix(t, "positive "):
			op = ">"
		case strings.HasPrefix(t, "nonnegative ") || strings.HasPrefix(t, "unsigned "):
			op = ">="
		case strings.HasPrefix(t, "nonzero "):
			op = "!="
		}
	}
	switch {
	case op == ">" && f <= 0:
		return fmt.Errorf("must be more than 0, not %v", f)
	case op == ">=" && f < 0:
		return fmt.Errorf("must be 0 or more, not %v", f)
	case op == "!=" && f == 0:
		return fmt.Errorf("cannot be 0")
	}
	return nil
}

// unwrap removes parentheses around the whole of t: "(list of string)".
func unwrap(t string) string {
	for len(t) >= 2 && t[0] == '(' && t[len(t)-1] == ')' {
		depth := 0
		whole := true
		for i := 0; i < len(t)-1; i++ {
			switch t[i] {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 {
				whole = false // the first ( closes before the end
				break
			}
		}
		if !whole {
			return t
		}
		t = strings.TrimSpace(t[1 : len(t)-1])
	}
	return t
}

// splitOr splits a type at its top-level " or " ("null or string or signed
// integer"), outside parentheses and quoted values. ok is false when it cannot
// tell where the parts are (a pattern or a value may itself hold " or ", or a
// parenthesis): then the type is left to NixOS.
func splitOr(t string) (parts []string, ok bool) {
	depth, start, quoted := 0, 0, false
	for i := 0; i < len(t); i++ {
		switch {
		case t[i] == '"' && (i == 0 || t[i-1] != '\\'):
			quoted = !quoted
		case quoted:
		case t[i] == '(':
			depth++
		case t[i] == ')':
			depth--
			if depth < 0 {
				return nil, false
			}
		case depth == 0 && strings.HasPrefix(t[i:], " or "):
			left := strings.TrimSuffix(strings.TrimSpace(t[start:i]), ",")
			if strings.Contains(left, "matching the pattern ") {
				return nil, false
			}
			parts = append(parts, left)
			start = i + len(" or ")
		}
	}
	if depth != 0 || quoted {
		return nil, false
	}
	return append(parts, strings.TrimSpace(t[start:])), true
}

var (
	reCache   = map[string]*regexp.Regexp{}
	reCacheMu sync.Mutex
)

// posixRegexp compiles a NixOS pattern (POSIX extended, matched against the
// whole string like builtins.match). It returns nil when Go cannot read it.
func posixRegexp(pat string) *regexp.Regexp {
	reCacheMu.Lock()
	defer reCacheMu.Unlock()
	if re, ok := reCache[pat]; ok {
		return re
	}
	re, err := regexp.Compile(`^(?:` + pat + `)$`)
	if err != nil {
		re = nil
	}
	reCache[pat] = re
	return re
}
