// Package themes holds the TUI's color themes: small text files, one per
// theme, that anyone can copy and change (see README.md). Built-in themes are
// embedded; your own go in ~/.config/gennix/themes/<name>.theme.
package themes

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

//go:embed *.theme
var builtin embed.FS

// Default is the theme without a choice.
const Default = "nixos"

// Keys are the colors every theme sets (code is the Chroma style instead).
var Keys = []string{"accent", "accent-deep", "mauve", "green", "yellow", "red", "peach",
	"text", "subtle", "border", "surface", "selection", "on-color"}

// Theme is a parsed theme: per key a color for a light and a dark background.
type Theme struct {
	ID    string // file name without .theme
	Name  string
	Color map[string][2]string
	Code  [2]string // Chroma styles for code blocks
	Flag  []string  // optional: colors of a small waving flag in the header (flag: #E40303 …)
}

var hex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Parse reads a theme file; it says what is wrong rather than guessing.
func Parse(id string, b []byte) (Theme, error) {
	t := Theme{ID: id, Name: id, Color: map[string][2]string{}}
	for i, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			return t, fmt.Errorf("%s.theme:%d: want \"key: color\", got %q", id, i+1, l)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		vals := strings.Fields(v)
		if len(vals) == 1 {
			vals = append(vals, vals[0])
		}
		switch {
		case k == "name":
			t.Name = v
		case k == "flag":
			for _, f := range strings.Fields(v) {
				if !hex.MatchString(f) {
					return t, fmt.Errorf("%s.theme:%d: flag wants colors like #E40303, got %q", id, i+1, f)
				}
			}
			t.Flag = strings.Fields(v)
		case k == "code":
			if len(vals) != 2 {
				return t, fmt.Errorf("%s.theme:%d: code wants one or two style names", id, i+1)
			}
			t.Code = [2]string{vals[0], vals[1]}
		default:
			known := false
			for _, kk := range Keys {
				known = known || kk == k
			}
			if !known {
				return t, fmt.Errorf("%s.theme:%d: unknown key %q (known: %s, name, code)", id, i+1, k, strings.Join(Keys, ", "))
			}
			if len(vals) != 2 || !hex.MatchString(vals[0]) || !hex.MatchString(vals[1]) {
				return t, fmt.Errorf("%s.theme:%d: %s wants one or two colors like #7EBAE4, got %q", id, i+1, k, v)
			}
			t.Color[k] = [2]string{vals[0], vals[1]}
		}
	}
	var missing []string
	for _, k := range Keys {
		if _, ok := t.Color[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return t, fmt.Errorf("%s.theme: missing %s", id, strings.Join(missing, ", "))
	}
	if t.Code[0] == "" {
		t.Code = [2]string{"github", "monokai"}
	}
	return t, nil
}

// Dir is where your own themes and your choice live.
func Dir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "gennix")
}

// List gives the ids of all themes: built-in and your own, sorted, the
// default first.
func List() []string {
	seen := map[string]bool{}
	ents, _ := builtin.ReadDir(".")
	for _, e := range ents {
		seen[strings.TrimSuffix(e.Name(), ".theme")] = true
	}
	if d := Dir(); d != "" {
		mine, _ := filepath.Glob(filepath.Join(d, "themes", "*.theme"))
		for _, p := range mine {
			seen[strings.TrimSuffix(filepath.Base(p), ".theme")] = true
		}
	}
	out := []string{Default}
	var rest []string
	for id := range seen {
		if id != Default {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// Load reads a theme by id: your own file first, then the built-in one.
func Load(id string) (Theme, error) {
	if strings.ContainsAny(id, `/\`) || id == "" {
		return Theme{}, fmt.Errorf("%q is not a theme name", id)
	}
	if d := Dir(); d != "" {
		if b, err := os.ReadFile(filepath.Join(d, "themes", id+".theme")); err == nil {
			return Parse(id, b)
		}
	}
	b, err := builtin.ReadFile(id + ".theme")
	if err != nil {
		return Theme{}, fmt.Errorf("no theme %q (there are: %s)", id, strings.Join(List(), ", "))
	}
	return Parse(id, b)
}

// Chosen is the theme to use: GENNIX_THEME, else the one saved with Save,
// else the default.
func Chosen() string {
	if t := strings.TrimSpace(os.Getenv("GENNIX_THEME")); t != "" {
		return t
	}
	if d := Dir(); d != "" {
		if b, err := os.ReadFile(filepath.Join(d, "theme")); err == nil {
			if t := strings.TrimSpace(string(b)); t != "" {
				return t
			}
		}
	}
	return Default
}

// Save remembers a choice for the next start.
func Save(id string) error {
	d := Dir()
	if d == "" {
		return fmt.Errorf("no config folder")
	}
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(d, "theme"), []byte(id+"\n"), 0o644)
}

func writeFile(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

// Own reports whether you have your own version of the theme (a file in
// ~/.config/gennix/themes), which is used instead of the built-in one.
func Own(id string) bool {
	d := Dir()
	if d == "" || strings.ContainsAny(id, `/\`) {
		return false
	}
	_, err := os.Stat(filepath.Join(d, "themes", id+".theme"))
	return err == nil
}

// Builtin reports whether gennix comes with this theme.
func Builtin(id string) bool {
	_, err := builtin.ReadFile(id + ".theme")
	return err == nil
}

// SetColor changes one color of a theme and saves it as your own version of
// that theme. A color is "#RRGGBB" (both backgrounds) or "#RRGGBB #RRGGBB"
// (light, dark).
func SetColor(t Theme, key, value string) (Theme, error) {
	known := false
	for _, k := range Keys {
		known = known || k == key
	}
	if !known {
		return t, fmt.Errorf("unknown color %q", key)
	}
	vals := strings.Fields(value)
	if len(vals) == 1 {
		vals = append(vals, vals[0])
	}
	if len(vals) != 2 || !hex.MatchString(vals[0]) || !hex.MatchString(vals[1]) {
		return t, fmt.Errorf("a color is like #7EBAE4, or two (light and dark background): #3B6CB5 #7EBAE4")
	}
	c := map[string][2]string{}
	for k, v := range t.Color {
		c[k] = v
	}
	c[key] = [2]string{strings.ToUpper(vals[0]), strings.ToUpper(vals[1])}
	t.Color = c
	return t, Write(t)
}

// Write saves a theme as your own file (~/.config/gennix/themes/<id>.theme).
func Write(t Theme) error {
	d := Dir()
	if d == "" {
		return fmt.Errorf("no config folder")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: your own version (gennix settings). Delete this file for the built-in colors.\n", t.Name)
	fmt.Fprintf(&b, "name: %s\n", t.Name)
	for _, k := range Keys {
		c := t.Color[k]
		fmt.Fprintf(&b, "%-12s %s %s\n", k+":", c[0], c[1])
	}
	if t.Code[0] != "" {
		fmt.Fprintf(&b, "code: %s %s\n", t.Code[0], t.Code[1])
	}
	if len(t.Flag) > 0 {
		fmt.Fprintf(&b, "flag: %s\n", strings.Join(t.Flag, " "))
	}
	return writeFile(filepath.Join(d, "themes", t.ID+".theme"), []byte(b.String()))
}

// Reset removes your own version of a built-in theme: its colors are the
// built-in ones again.
func Reset(id string) error {
	if !Builtin(id) {
		return fmt.Errorf("%s is your own theme; there is no built-in version to go back to", id)
	}
	err := os.Remove(filepath.Join(Dir(), "themes", id+".theme"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
