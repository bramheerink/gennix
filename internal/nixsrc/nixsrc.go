// Package nixsrc reads hand-written .nix files with tree-sitter-nix. Parsing is
// lossless: byte offsets are exact, so edits can be surgical without losing
// comments or formatting.
//
// It flattens a NixOS module into "leaves" (option path + line + value) and
// classifies every value: a fixed value (gennix can edit it, also inside
// lib.mkDefault/mkForce), a package list (packages can be switched on/off), or
// code (read-only). It also records the nested attribute-set blocks, so new
// settings can be placed next to related ones.
package nixsrc

import (
	"fmt"
	"gennix/internal/nixexpr"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"

	nix "gennix/internal/tsnix"
)

type Kind int

const (
	Literal     Kind = iota // fixed value: text, number, on/off, or a list of those
	PackageList             // with pkgs; [ a b ] or [ pkgs.a pkgs.b ]
	Code                    // anything that is computed
)

func (k Kind) String() string {
	return [...]string{"fixed value", "package list", "code"}[k]
}

type Binding struct {
	Segs   []string // option path segments, unquoted: [fileSystems / device]
	Path   string   // display form: fileSystems."/".device
	Line   int      // 1-based
	Kind   Kind
	Detail string // human description, e.g. "on/off", "conditional (mkIf)"
	Value  string // source text of the editable value (inside a wrapper)

	Wrapper string // "", "mkDefault", "mkForce" or "mkOverride"
	Prio    int    // module priority of this definition: 100 plain, 1000 mkDefault, 50 mkForce

	Start, End         uint // byte range of the editable value
	NodeStart, NodeEnd uint // byte range of the whole binding (path = value;)

	IndentedString bool // the value is a ''…'' string
	MultiLine      bool // the value (a list) spans several lines

	// package lists
	Items      []string
	ItemRanges [][2]uint
	ListClose  uint   // offset of the ]
	ItemPrefix string // "" for with pkgs; [ a ], "pkgs." for [ pkgs.a ]
	Partial    bool   // more items are added by code (list ++ …)
}

// Block is a nested attribute set, e.g. services.pipewire = { … }.
type Block struct {
	Segs               []string // path of the block; nil for the module body
	Open, Close        uint     // offsets of { and }
	Indent             string   // indentation of bindings inside
	Inline             bool     // the block is written on one line
	Plain              bool     // a plain { } (not rec, not computed)
	NodeStart, NodeEnd uint     // the binding that holds the block (not for the body)
}

type File struct {
	Path     string
	Bindings []Binding
	Blocks   []Block  // nested blocks, including the body (Segs nil) when found
	Imports  []string // local files (resolved to absolute paths)
	External []string // imports that cannot be followed locally
	HasError bool     // the file has syntax errors

	Src     []byte
	HasBody bool  // the module's main { … } was found
	Body    Block // where new top-level settings go (explicit config = { … } when present)

	Fetches []Fetch // downloads bound in let blocks (fetchGit, fetchTarball)

	// the module's imports = [ … ] list
	HasImports   bool
	ImportsClose uint      // offset of the ]
	ImportItems  [][2]uint // byte range per item

	// the module function's arguments ({ config, pkgs, ... }:)
	HasFormals  bool
	FormalsOpen uint     // offset of the {
	Formals     []string // argument names
}

func Parse(path string) (*File, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseBytes(path, src)
}

// ParseBytes parses src as if it lived at path (for resolving imports).
func ParseBytes(path string, src []byte) (*File, error) {
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(sitter.NewLanguage(nix.GetLanguage())); err != nil {
		return nil, err
	}
	tree := p.Parse(src, nil)
	if tree == nil {
		return nil, fmt.Errorf("%s: could not parse", path)
	}
	defer tree.Close()
	root := tree.RootNode()
	w := &walker{src: src, file: &File{Path: path, HasError: root.HasError(), Src: src}, dir: filepath.Dir(path)}
	w.node(root, nil)
	w.findBody(root)
	return w.file, nil
}

// Tree parses root and follows all local imports (breadth-first, no duplicates).
func Tree(root string) ([]*File, error) {
	var out []*File
	seen := map[string]bool{}
	queue := []string{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] {
			continue
		}
		seen[p] = true
		f, err := Parse(p)
		if err != nil {
			if len(out) == 0 {
				return nil, err
			}
			out = append(out, &File{Path: p, External: []string{"(unreadable: " + err.Error() + ")"}})
			continue
		}
		out = append(out, f)
		queue = append(queue, f.Imports...)
	}
	return out, nil
}

// HasPrefix reports whether segs starts with prefix.
func HasPrefix(segs, prefix []string) bool {
	if len(prefix) > len(segs) {
		return false
	}
	for i := range prefix {
		if segs[i] != prefix[i] {
			return false
		}
	}
	return true
}

// Equal reports whether two paths are the same.
func Equal(a, b []string) bool { return len(a) == len(b) && HasPrefix(a, b) }

// Find returns the leaves that determine (part of) option.
func (f *File) Find(option string) []Binding {
	segs := SplitPath(option)
	var out []Binding
	for _, b := range f.Bindings {
		if HasPrefix(b.Segs, segs) || HasPrefix(segs, b.Segs) {
			out = append(out, b)
		}
	}
	return out
}

type walker struct {
	src  []byte
	file *File
	dir  string
}

func (w *walker) text(n *sitter.Node) string { return string(w.src[n.StartByte():n.EndByte()]) }

func (w *walker) node(n *sitter.Node, prefix []string) {
	switch n.Kind() {
	case "let_expression":
		// let bindings are local variables, not options: only the body counts
		// (but downloads bound there are recorded, for converting to a flake).
		for i := uint(0); i < n.NamedChildCount(); i++ {
			if c := n.NamedChild(i); c.Kind() == "binding_set" {
				w.fetches(c)
			}
		}
		if b := n.ChildByFieldName("body"); b != nil {
			w.node(b, prefix)
		}
		return
	case "inherit", "inherit_from":
		return
	case "binding":
		ap, ex := n.ChildByFieldName("attrpath"), n.ChildByFieldName("expression")
		if ap == nil || ex == nil {
			return
		}
		segs := append(append([]string(nil), prefix...), w.attrpath(ap)...)
		if len(segs) > 0 && segs[0] == "config" && len(prefix) == 0 {
			segs = segs[1:] // modules with an explicit config = { … }
		}
		w.value(segs, n, ex)
		return
	}
	for i := uint(0); i < n.NamedChildCount(); i++ {
		w.node(n.NamedChild(i), prefix)
	}
}

func (w *walker) block(segs []string, holder, ex *sitter.Node) Block {
	b := Block{
		Segs: segs, Open: ex.StartByte(), Close: ex.EndByte() - 1,
		Inline: !strings.Contains(w.text(ex), "\n"),
		Plain:  ex.Kind() == "attrset_expression",
		Indent: "  ",
	}
	if holder != nil {
		b.NodeStart, b.NodeEnd = holder.StartByte(), holder.EndByte()
		b.Indent = lineIndent(w.src, holder.StartByte()) + "  "
	}
	if bs := firstNonComment(ex); bs != nil && bs.NamedChildCount() > 0 {
		first := firstNonComment(bs)
		if first == nil {
			first = bs.NamedChild(0)
		}
		ls := LineStart(w.src, first.StartByte())
		if ind := string(w.src[ls:first.StartByte()]); strings.TrimSpace(ind) == "" {
			b.Indent = ind
		}
	}
	return b
}

func (w *walker) value(segs []string, b, ex *sitter.Node) {
	if k := ex.Kind(); k == "attrset_expression" || k == "rec_attrset_expression" {
		w.file.Blocks = append(w.file.Blocks, w.block(segs, b, ex))
		before := len(w.file.Bindings)
		for i := uint(0); i < ex.NamedChildCount(); i++ {
			w.node(ex.NamedChild(i), segs)
		}
		if len(w.file.Bindings) > before {
			return
		}
	}
	if len(segs) == 0 {
		return // e.g. config = lib.mkIf …: nothing to show as a single setting
	}
	if len(segs) == 1 && segs[0] == "imports" {
		w.imports(ex)
		return
	}
	bd := Binding{
		Segs: segs, Path: RenderPath(segs), Line: int(b.StartPosition().Row) + 1,
		NodeStart: b.StartByte(), NodeEnd: b.EndByte(), Prio: 100,
	}
	val := ex
	if fn, arg, prio, ok := w.wrapper(ex); ok {
		// lib.mkDefault "x": the value inside is editable, the wrapper is kept.
		if k, _, _ := w.classify(arg); k == Literal {
			bd.Wrapper, bd.Prio, val = fn, prio, arg
		}
	}
	bd.Kind, bd.Detail, bd.Items = w.classify(val)
	if bd.Wrapper != "" {
		bd.Detail = map[string]string{"mkDefault": "default (mkDefault)", "mkForce": "forced (mkForce)", "mkOverride": "override (mkOverride)"}[bd.Wrapper] + ", " + bd.Detail
	}
	bd.Value = w.text(val)
	bd.Start, bd.End = val.StartByte(), val.EndByte()
	bd.IndentedString = val.Kind() == "indented_string_expression"
	bd.MultiLine = strings.Contains(bd.Value, "\n")
	if bd.Kind == PackageList {
		w.packageList(&bd, val)
	}
	w.file.Bindings = append(w.file.Bindings, bd)
}

// wrapper recognizes lib.mkDefault v / mkForce v / mkOverride N v.
func (w *walker) wrapper(n *sitter.Node) (name string, arg *sitter.Node, prio int, ok bool) {
	if n.Kind() != "apply_expression" {
		return
	}
	fn, arg := n.ChildByFieldName("function"), n.ChildByFieldName("argument")
	if fn == nil || arg == nil {
		return
	}
	switch strings.TrimPrefix(w.text(fn), "lib.") {
	case "mkDefault":
		return "mkDefault", arg, 1000, true
	case "mkForce":
		return "mkForce", arg, 50, true
	}
	if fn.Kind() == "apply_expression" {
		inner, num := fn.ChildByFieldName("function"), fn.ChildByFieldName("argument")
		if inner != nil && num != nil && strings.TrimPrefix(w.text(inner), "lib.") == "mkOverride" {
			if p, err := strconv.Atoi(w.text(num)); err == nil {
				return "mkOverride", arg, p, true
			}
		}
	}
	return
}

// listNode returns the [ … ] node of a package list value.
func listNode(n *sitter.Node) *sitter.Node {
	switch n.Kind() {
	case "with_expression":
		return listNode(n.ChildByFieldName("body"))
	case "binary_expression":
		return listNode(n.ChildByFieldName("left"))
	case "list_expression":
		return n
	}
	return nil
}

func (w *walker) packageList(bd *Binding, val *sitter.Node) {
	list := listNode(val)
	if list == nil {
		return
	}
	bd.ListClose = list.EndByte() - 1
	bd.MultiLine = strings.Contains(w.text(list), "\n")
	for _, el := range elements(list) {
		bd.ItemRanges = append(bd.ItemRanges, [2]uint{el.StartByte(), el.EndByte()})
	}
	if val.Kind() != "with_expression" && !(val.Kind() == "binary_expression" && val.ChildByFieldName("left").Kind() == "with_expression") {
		bd.ItemPrefix = "pkgs."
	}
	bd.Partial = strings.Contains(bd.Detail, "more added by code")
}

// elements returns the list items, skipping comments.
func elements(list *sitter.Node) []*sitter.Node {
	var out []*sitter.Node
	for i := uint(0); i < list.NamedChildCount(); i++ {
		if c := list.NamedChild(i); c.Kind() != "comment" {
			out = append(out, c)
		}
	}
	return out
}

func (w *walker) imports(ex *sitter.Node) {
	if ex.Kind() != "list_expression" {
		w.file.External = append(w.file.External, w.text(ex))
		return
	}
	if !w.file.HasImports {
		w.file.HasImports, w.file.ImportsClose = true, ex.EndByte()-1
		for _, el := range elements(ex) {
			w.file.ImportItems = append(w.file.ImportItems, [2]uint{el.StartByte(), el.EndByte()})
		}
	}
	for _, el := range elements(ex) {
		if el.Kind() == "path_expression" && !hasKind(el, "interpolation") {
			p := filepath.Join(w.dir, w.text(el))
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				p = filepath.Join(p, "default.nix")
			}
			w.file.Imports = append(w.file.Imports, p)
			continue
		}
		w.file.External = append(w.file.External, strings.Join(strings.Fields(w.text(el)), " "))
	}
}

// pkgItems returns the package names of a list whose items are all package
// references (bare names inside with pkgs, or pkgs.x), or ok=false.
func (w *walker) pkgItems(list *sitter.Node, bare bool) (items []string, ok bool) {
	for _, el := range elements(list) {
		k := el.Kind()
		t := w.text(el)
		switch {
		case bare && (k == "variable_expression" || k == "select_expression"):
			items = append(items, t)
		case !bare && k == "select_expression" && strings.HasPrefix(t, "pkgs."):
			items = append(items, strings.TrimPrefix(t, "pkgs."))
		default:
			return nil, false
		}
	}
	return items, true
}

func (w *walker) classify(n *sitter.Node) (Kind, string, []string) {
	switch n.Kind() {
	case "string_expression", "indented_string_expression":
		if hasKind(n, "interpolation") {
			return Code, "text with variables", nil
		}
		if n.Kind() == "indented_string_expression" {
			return Literal, "text block", nil
		}
		return Literal, "text", nil
	case "path_expression":
		if hasKind(n, "interpolation") {
			return Code, "path with variables", nil
		}
		return Literal, "file path", nil
	case "integer_expression", "float_expression":
		return Literal, "number", nil
	case "unary_expression":
		if a := n.NamedChild(0); a != nil && (a.Kind() == "integer_expression" || a.Kind() == "float_expression") {
			return Literal, "number", nil
		}
	case "variable_expression":
		switch t := w.text(n); t {
		case "true", "false":
			return Literal, "on/off", nil
		case "null":
			return Literal, "empty (null)", nil
		default:
			return Code, "refers to " + t, nil
		}
	case "list_expression":
		els := elements(n)
		if items, ok := w.pkgItems(n, false); ok && len(els) > 0 {
			return PackageList, fmt.Sprintf("package list (%d)", len(items)), items
		}
		for _, el := range els {
			if k, _, _ := w.classify(el); k != Literal {
				return Code, "list with code", nil
			}
		}
		return Literal, "list", nil
	case "with_expression":
		// with extends as far as possible: with pkgs; [ a ] ++ rest is
		// with pkgs; ([ a ] ++ rest), so the list can sit inside a ++.
		body := n.ChildByFieldName("body")
		partial := false
		if body != nil && body.Kind() == "binary_expression" {
			if op := body.ChildByFieldName("operator"); op != nil && w.text(op) == "++" {
				body, partial = body.ChildByFieldName("left"), true
			}
		}
		if body != nil && body.Kind() == "list_expression" {
			if items, ok := w.pkgItems(body, true); ok {
				if partial {
					return PackageList, fmt.Sprintf("package list (%d, more added by code)", len(items)), items
				}
				return PackageList, fmt.Sprintf("package list (%d)", len(items)), items
			}
			return Code, "list with code", nil
		}
	case "binary_expression":
		// [ … ] ++ lib.optionals cond [ … ]: the fixed left part is editable.
		if op := n.ChildByFieldName("operator"); op != nil && w.text(op) == "++" {
			if left := n.ChildByFieldName("left"); left != nil {
				if k, _, items := w.classify(left); k == PackageList {
					return PackageList, fmt.Sprintf("package list (%d, more added by code)", len(items)), items
				}
			}
		}
		return Code, "computed", nil
	case "apply_expression":
		fn := n
		for fn.Kind() == "apply_expression" {
			fn = fn.ChildByFieldName("function")
		}
		name := w.text(fn)
		switch strings.TrimPrefix(name, "lib.") {
		case "mkIf":
			return Code, "conditional (mkIf)", nil
		case "mkDefault":
			return Code, "soft default (mkDefault)", nil
		case "mkForce":
			return Code, "forced (mkForce)", nil
		case "mkMerge":
			return Code, "merged (mkMerge)", nil
		}
		return Code, "computed with " + name, nil
	case "select_expression":
		return Code, "follows " + w.text(n), nil
	case "if_expression":
		return Code, "if/then/else", nil
	case "function_expression":
		return Code, "function", nil
	}
	return Code, "code", nil
}

func hasKind(n *sitter.Node, kind string) bool {
	if n.Kind() == kind {
		return true
	}
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if hasKind(n.NamedChild(i), kind) {
			return true
		}
	}
	return false
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_'-]*$`)

// attrpath returns the unquoted segments of an attribute path:
// users.users."aph".x -> [users users aph x].
func (w *walker) attrpath(ap *sitter.Node) []string {
	var segs []string
	for i := uint(0); i < ap.NamedChildCount(); i++ {
		c := ap.NamedChild(i)
		t := w.text(c)
		if c.Kind() == "string_expression" && !hasKind(c, "interpolation") {
			if u, err := strconv.Unquote(t); err == nil {
				t = u
			} else {
				t = strings.Trim(t, `"`)
			}
		}
		segs = append(segs, t)
	}
	return segs
}

// RenderPath renders segments as Nix, quoting where needed: [fileSystems /] ->
// fileSystems."/".
func RenderPath(segs []string) string {
	out := make([]string, len(segs))
	for i, s := range segs {
		if nixexpr.Ident(s) {
			out[i] = s
		} else {
			// always a plain string: a name is data, never code (${…} would
			// run as Nix)
			out[i] = NixString(s)
		}
	}
	return strings.Join(out, ".")
}

// NixString renders s as a Nix string literal.
func NixString(s string) string { return nixexpr.Quote(s) } // Nix escapes, not Go's (\u00a0 means nothing to Nix)

// QuotePath turns a dotted option path (possibly with quoted segments) into Nix syntax.
func QuotePath(option string) string { return RenderPath(SplitPath(option)) }

// findBody locates the module's main attribute set ({ config, pkgs, ... }: { … }),
// or its explicit config = { … } block when the module declares options.
func (w *walker) findBody(root *sitter.Node) {
	n := root
	for n != nil {
		switch n.Kind() {
		case "source_code", "parenthesized_expression":
			n = firstNonComment(n)
		case "function_expression", "let_expression":
			if fm := n.ChildByFieldName("formals"); fm != nil && !w.file.HasFormals {
				w.file.HasFormals, w.file.FormalsOpen = true, fm.StartByte()
				for i := uint(0); i < fm.NamedChildCount(); i++ {
					if c := fm.NamedChild(i); c.Kind() == "formal" {
						if nm := c.ChildByFieldName("name"); nm != nil {
							w.file.Formals = append(w.file.Formals, w.text(nm))
						}
					}
				}
			}
			n = n.ChildByFieldName("body")
		case "attrset_expression", "rec_attrset_expression":
			w.file.HasBody = true
			w.file.Body = w.block(nil, nil, n)
			if cfg := w.configBlock(n); cfg != nil {
				w.file.Body = *cfg
			}
			return
		default:
			return
		}
	}
}

// configBlock returns the block of an explicit top-level config = { … }.
func (w *walker) configBlock(body *sitter.Node) *Block {
	for _, blk := range w.file.Blocks {
		if len(blk.Segs) == 0 && blk.Open > body.StartByte() && blk.Close < body.EndByte() {
			// a block whose path was stripped to nothing is config = { … }
			b := blk
			return &b
		}
	}
	return nil
}

func firstNonComment(n *sitter.Node) *sitter.Node {
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if c := n.NamedChild(i); c.Kind() != "comment" {
			return c
		}
	}
	return nil
}

// LineStart returns the offset of the start of the line containing pos.
func LineStart(src []byte, pos uint) uint {
	for pos > 0 && src[pos-1] != '\n' {
		pos--
	}
	return pos
}

// LineEnd returns the offset of the newline ending the line containing pos (or len(src)).
func LineEnd(src []byte, pos uint) uint {
	for pos < uint(len(src)) && src[pos] != '\n' {
		pos++
	}
	return pos
}

func lineIndent(src []byte, pos uint) string {
	ls := LineStart(src, pos)
	e := ls
	for e < uint(len(src)) && (src[e] == ' ' || src[e] == '\t') {
		e++
	}
	return string(src[ls:e])
}

// LineIndent returns the leading whitespace of the line containing pos.
func LineIndent(src []byte, pos uint) string { return lineIndent(src, pos) }

// SplitPath splits an option path into its segments, honoring quotes:
// fileSystems."/boot".device -> [fileSystems /boot device].
func SplitPath(p string) []string {
	var segs []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c == '"':
			inQuote = !inQuote
		case c == '\\' && inQuote && i+1 < len(p):
			i++
			cur.WriteByte(p[i])
		case c == '.' && !inQuote:
			segs = append(segs, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(segs, cur.String())
}

// Fetch is a download bound in a let block, e.g.
// nixos-hardware = builtins.fetchGit { url = "…"; ref = "master"; };
type Fetch struct {
	Name       string // the let variable
	Fn         string // fetchGit or fetchTarball
	URL        string
	Ref, Rev   string
	Line       int
	Start, End uint // byte range of the fetch expression
}

var fetchFns = map[string]string{
	"builtins.fetchGit": "fetchGit", "fetchGit": "fetchGit",
	"builtins.fetchTarball": "fetchTarball", "fetchTarball": "fetchTarball",
}

func (w *walker) fetches(bs *sitter.Node) {
	for i := uint(0); i < bs.NamedChildCount(); i++ {
		b := bs.NamedChild(i)
		if b.Kind() != "binding" {
			continue
		}
		ap, ex := b.ChildByFieldName("attrpath"), b.ChildByFieldName("expression")
		if ap == nil || ex == nil || ex.Kind() != "apply_expression" {
			continue
		}
		fn, arg := ex.ChildByFieldName("function"), ex.ChildByFieldName("argument")
		kind, ok := fetchFns[w.text(fn)]
		if !ok || arg == nil {
			continue
		}
		f := Fetch{Name: w.text(ap), Fn: kind, Line: int(b.StartPosition().Row) + 1, Start: ex.StartByte(), End: ex.EndByte()}
		str := func(n *sitter.Node) string {
			if n == nil || n.Kind() != "string_expression" || hasKind(n, "interpolation") {
				return ""
			}
			s, _ := strconv.Unquote(w.text(n))
			return s
		}
		switch arg.Kind() {
		case "string_expression":
			f.URL = str(arg)
		case "attrset_expression":
			if set := firstNonComment(arg); set != nil {
				for j := uint(0); j < set.NamedChildCount(); j++ {
					kv := set.NamedChild(j)
					if kv.Kind() != "binding" {
						continue
					}
					switch v := str(kv.ChildByFieldName("expression")); w.text(kv.ChildByFieldName("attrpath")) {
					case "url":
						f.URL = v
					case "ref":
						f.Ref = v
					case "rev":
						f.Rev = v
					}
				}
			}
		}
		if f.URL != "" {
			w.file.Fetches = append(w.file.Fetches, f)
		}
	}
}
