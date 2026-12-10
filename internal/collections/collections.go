// Package collections reads and writes collections: named sets of software
// and settings in ~/nixos/collections/<id>.nix that can be copied onto a
// machine's configuration. The design is fixed in docs/COLLECTIONS.md:
// a collection is never imported or linked, it is only copied.
package collections

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gennix/internal/nixexpr"
	"gennix/internal/nixsrc"
)

// DirName is the directory below the store (~/nixos) that holds collections.
const DirName = "collections"

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ValidID reports whether id can be a collection's file name.
func ValidID(id string) error {
	if !idRe.MatchString(id) {
		return fmt.Errorf("invalid collection name %q: use lowercase letters, digits and '-'", id)
	}
	return nil
}

// Item is one thing a collection holds: a setting with a fixed value, or
// packages.
type Item struct {
	Option string // the setting; "" for packages
	Value  any    // as encoding/json decodes it: bool, float64, string, nil, []any
	Pkgs   []string
}

// Text is the item as Nix, for showing.
func (it Item) Text() string {
	if it.Option == "" {
		return "software: " + strings.Join(it.Pkgs, " ")
	}
	return it.Option + " = " + nixexpr.Value(it.Value)
}

// Skip is something in the file that cannot be copied, and why.
type Skip struct {
	What string
	Why  string
}

type Collection struct {
	ID          string // the file name without .nix
	Name        string // the first comment line
	Description string // the comment lines after it
	Path        string
	Items       []Item
	Skipped     []Skip
}

// Dir is where the collections of the store root live.
func Dir(root string) string { return filepath.Join(root, DirName) }

// Path is the file of collection id.
func Path(root, id string) string { return filepath.Join(Dir(root), id+".nix") }

// List loads every collection, sorted by name. A file that cannot be read is
// listed with the reason as its only skip.
func List(root string) ([]Collection, error) {
	entries, err := os.ReadDir(Dir(root))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Collection
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".nix")
		if !ok || e.IsDir() || ValidID(id) != nil {
			continue
		}
		c, err := Load(filepath.Join(Dir(root), e.Name()))
		if err != nil {
			c = Collection{ID: id, Name: id, Path: filepath.Join(Dir(root), e.Name()), Skipped: []Skip{{What: e.Name(), Why: err.Error()}}}
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// Find loads collection id.
func Find(root, id string) (Collection, error) {
	if err := ValidID(id); err != nil {
		return Collection{}, err
	}
	p := Path(root, id)
	if _, err := os.Stat(p); err != nil {
		return Collection{}, fmt.Errorf("there is no collection %q (gennix collection list)", id)
	}
	return Load(p)
}

// Load reads a collection file: what can be copied becomes an item, the rest
// is skipped with a reason.
func Load(path string) (Collection, error) {
	f, err := nixsrc.Parse(path)
	if err != nil {
		return Collection{}, err
	}
	if f.HasError {
		return Collection{}, fmt.Errorf("%s has syntax errors", filepath.Base(path))
	}
	c := Collection{ID: strings.TrimSuffix(filepath.Base(path), ".nix"), Path: path}
	c.Name, c.Description = header(f.Src)
	if c.Name == "" {
		c.Name = c.ID
	}
	for _, imp := range append(append([]string{}, f.Imports...), f.External...) {
		c.Skipped = append(c.Skipped, Skip{What: "imports " + imp, Why: "a collection is copied, so it cannot import other files"})
	}
	for _, b := range f.Bindings {
		if it, why := item(b); why != "" {
			c.Skipped = append(c.Skipped, Skip{What: b.Path, Why: why})
		} else {
			c.Items = append(c.Items, it)
		}
	}
	return c, nil
}

func item(b nixsrc.Binding) (Item, string) {
	if b.Kind == nixsrc.PackageList {
		if b.Path != "environment.systemPackages" {
			return Item{}, "only environment.systemPackages can be copied as software"
		}
		if b.Partial {
			return Item{}, "part of this list is computed"
		}
		return Item{Pkgs: append([]string{}, b.Items...)}, ""
	}
	return Setting(b)
}

// Setting turns a setting in a file into an item, or says why it cannot be
// copied to another machine.
func Setting(b nixsrc.Binding) (Item, string) {
	if why := MachineSpecific(b.Path); why != "" {
		return Item{}, why
	}
	if b.Kind != nixsrc.Literal {
		return Item{}, "computed (" + b.Detail + "): it may mean something else on another machine"
	}
	if b.Detail == "file path" {
		return Item{}, "a file path: the file is not on another machine"
	}
	v, ok := Value(b.Value)
	if !ok {
		return Item{}, "not a plain value"
	}
	return Item{Option: b.Path, Value: v}, ""
}

// machine-specific settings: they describe one machine's hardware, disks or
// identity, and never belong in a collection
var machinePrefixes = []string{
	"fileSystems", "swapDevices", "boot", "hardware", "nixpkgs.hostPlatform",
	"nixpkgs.system", "networking.hostName", "networking.hostId",
	"networking.interfaces", "system.stateVersion", "powerManagement.cpuFreqGovernor",
	"services.xserver.videoDrivers",
}

// MachineSpecific says why option belongs to one machine, or "".
func MachineSpecific(option string) string {
	for _, p := range machinePrefixes {
		if option == p || strings.HasPrefix(option, p+".") {
			return "belongs to one machine (hardware, disks or its name)"
		}
	}
	return ""
}

// header reads the leading comment: the first line is the name, the rest the
// description.
func header(src []byte) (name, desc string) {
	var lines []string
	for _, l := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, "#") || t == "#" { // an empty # line ends it
			break
		}
		lines = append(lines, strings.TrimSpace(strings.TrimPrefix(t, "#")))
	}
	if len(lines) == 0 {
		return "", ""
	}
	return lines[0], strings.TrimSpace(strings.Join(lines[1:], "\n"))
}

// Render writes a collection as a readable NixOS module.
func Render(name, desc string, items []Item) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "# %s\n", oneLine(name))
	for _, l := range strings.Split(strings.TrimSpace(desc), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			fmt.Fprintf(&b, "# %s\n", l)
		}
	}
	b.WriteString("#\n# A gennix collection: applying it copies these settings into a\n# configuration once (see docs/COLLECTIONS.md in gennix).\n")
	var pkgs []string
	var sets []Item
	for _, it := range items {
		if it.Option == "" {
			pkgs = append(pkgs, it.Pkgs...)
		} else {
			sets = append(sets, it)
		}
	}
	sort.Slice(sets, func(i, j int) bool { return sets[i].Option < sets[j].Option })
	if len(pkgs) > 0 {
		b.WriteString("{ pkgs, ... }:\n{\n")
	} else {
		b.WriteString("{ ... }:\n{\n")
	}
	for _, it := range sets {
		fmt.Fprintf(&b, "  %s = %s;\n", it.Option, nixexpr.Value(it.Value))
	}
	if len(pkgs) > 0 {
		pkgs = uniq(pkgs)
		bare := true
		for _, p := range pkgs {
			for _, s := range strings.Split(p, ".") {
				bare = bare && nixexpr.Ident(s)
			}
		}
		if bare {
			fmt.Fprintf(&b, "  environment.systemPackages = with pkgs; [ %s ];\n", strings.Join(pkgs, " "))
		} else {
			var parts []string
			for _, p := range pkgs {
				parts = append(parts, nixexpr.Value(nixexpr.Pkg(p)))
			}
			fmt.Fprintf(&b, "  environment.systemPackages = [ %s ];\n", strings.Join(parts, " "))
		}
	}
	b.WriteString("}\n")
	return b.Bytes()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// Write saves collection id. It refuses to replace an existing one unless
// replace is set. The caller records the version.
func Write(root, id string, data []byte, replace bool) (string, error) {
	if err := ValidID(id); err != nil {
		return "", err
	}
	p := Path(root, id)
	if _, err := os.Stat(p); err == nil && !replace {
		return "", fmt.Errorf("a collection named %q already exists", id)
	}
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		return "", err
	}
	tmp := p + ".gennix-tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}
	return p, os.Rename(tmp, p)
}

// Value reads a Nix literal (text, number, on/off, null, or a list of those)
// as encoding/json would decode it. It reports false for anything else.
func Value(src string) (any, bool) {
	p := &lit{s: src}
	v, ok := p.value()
	p.space()
	return v, ok && p.i == len(p.s)
}

type lit struct {
	s string
	i int
}

func (p *lit) space() {
	for p.i < len(p.s) {
		switch {
		case strings.ContainsRune(" \t\r\n", rune(p.s[p.i])):
			p.i++
		case p.s[p.i] == '#':
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
		case strings.HasPrefix(p.s[p.i:], "/*"):
			end := strings.Index(p.s[p.i+2:], "*/")
			if end < 0 {
				p.i = len(p.s)
				return
			}
			p.i += end + 4
		default:
			return
		}
	}
}

func (p *lit) value() (any, bool) {
	p.space()
	if p.i >= len(p.s) {
		return nil, false
	}
	rest := p.s[p.i:]
	switch c := rest[0]; {
	case c == '"':
		for j := 1; j < len(rest); j++ {
			switch rest[j] {
			case '\\':
				j++
			case '"':
				p.i += j + 1
				return nixexpr.Unquote(rest[:j+1])
			}
		}
	case strings.HasPrefix(rest, "''"):
		for j := 2; j+1 < len(rest); j++ {
			if rest[j] != '\'' || rest[j+1] != '\'' {
				continue
			}
			if j+2 < len(rest) && strings.ContainsRune(`'$\`, rune(rest[j+2])) {
				j += 2 // an escape: ''' ''$ ''\
				continue
			}
			p.i += j + 2
			return nixexpr.Unquote(rest[:j+2])
		}
	case c == '[':
		p.i++
		out := []any{}
		for {
			p.space()
			if p.i < len(p.s) && p.s[p.i] == ']' {
				p.i++
				return out, true
			}
			v, ok := p.value()
			if !ok {
				return nil, false
			}
			out = append(out, v)
		}
	case c == '(':
		p.i++
		v, ok := p.value()
		p.space()
		if !ok || p.i >= len(p.s) || p.s[p.i] != ')' {
			return nil, false
		}
		p.i++
		return v, true
	case c == '-' || c >= '0' && c <= '9':
		j := 1
		for j < len(rest) && strings.ContainsRune("0123456789.eE+-", rune(rest[j])) && !(rest[j] == '-' && rest[j-1] != 'e' && rest[j-1] != 'E') {
			j++
		}
		f, err := strconv.ParseFloat(rest[:j], 64)
		if err != nil {
			return nil, false
		}
		p.i += j
		return f, true
	default:
		j := 0
		for j < len(rest) && (rest[j] == '_' || rest[j] >= 'a' && rest[j] <= 'z' || rest[j] >= 'A' && rest[j] <= 'Z' || rest[j] >= '0' && rest[j] <= '9') {
			j++
		}
		switch rest[:j] {
		case "true", "false":
			p.i += j
			return rest[:j] == "true", true
		case "null":
			p.i += j
			return nil, true
		}
	}
	return nil, false
}
