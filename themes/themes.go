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
