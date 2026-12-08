// Package nixedit edits hand-written .nix files surgically: only the byte range
// of one value, one binding or one list item changes; comments, layout and
// style stay intact. A change is first computed as a Plan (with a diff), so the
// caller can show it, verify it and roll it back.
//
// Placement of new settings is deterministic (see Set): next to related
// settings, never converting between dotted and nested style.
package nixedit

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gennix/internal/diff"
	"gennix/internal/nixexpr"
	"gennix/internal/nixsrc"
)

type Plan struct {
	File     string
	Old, New []byte
	Summary  string
}

func (p *Plan) Diff() string {
	return diff.Unified(diff.Lines(string(p.Old), string(p.New)), 2)
}

func (p *Plan) Write() error { return WriteFile(p.File, p.New) }

// WriteFile replaces path atomically, keeping its permissions. A symlink is
// followed (your dotfiles link stays a link; the file it points to changes).
// It never writes below /etc or /nix/store, whatever the permissions say:
// gennix changes its own copies, never the running system's configuration.
func WriteFile(path string, data []byte) error {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		path = r
	} else if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		path = filepath.Join(dir, filepath.Base(path)) // a new file
	}
	if err := Writable(path); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp := path + ".gennix-tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Writable refuses the places gennix must never change: the system's own
// configuration (/etc) and the Nix store.
func Writable(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for _, p := range []string{"/etc", "/nix/store", "/run", "/boot"} {
		if abs == p || strings.HasPrefix(abs, p+"/") {
			return fmt.Errorf("gennix does not change %s: it is part of the running system. Make your own copy with: gennix new <name>", abs)
		}
	}
	return nil
}

type hit struct {
	f *nixsrc.File
	b nixsrc.Binding
}

func (h hit) where() string { return fmt.Sprintf("%s:%d", h.f.Path, h.b.Line) }

type found struct {
	exact    []hit // binding with exactly this path
	cover    []hit // binding that sets a parent path as a whole (e.g. a list or code)
	children []hit // bindings below this path
}

func scan(root string, segs []string) ([]*nixsrc.File, found, error) {
	files, err := nixsrc.Tree(root)
	if err != nil {
		return nil, found{}, err
	}
	var fd found
	for _, f := range files {
		for _, b := range f.Bindings {
			switch {
			case nixsrc.Equal(b.Segs, segs):
				fd.exact = append(fd.exact, hit{f, b})
			case nixsrc.HasPrefix(segs, b.Segs):
				fd.cover = append(fd.cover, hit{f, b})
			case nixsrc.HasPrefix(b.Segs, segs):
				fd.children = append(fd.children, hit{f, b})
			}
		}
	}
	return files, fd, nil
}

func splice(src []byte, start, end uint, text string) []byte {
	out := make([]byte, 0, len(src)+len(text))
	out = append(out, src[:start]...)
	out = append(out, text...)
	return append(out, src[end:]...)
}

type edit struct {
	start, end uint
	text       string
}

// applyEdits applies non-overlapping edits from the end backwards.
func applyEdits(src []byte, edits []edit) []byte {
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	for _, e := range edits {
		src = splice(src, e.start, e.end, e.text)
	}
	return src
}

func validate(path string, src []byte) error {
	f, err := nixsrc.ParseBytes(path, src)
	if err != nil {
		return err
	}
	if f.HasError {
		return fmt.Errorf("internal error: the change would produce invalid Nix; nothing was changed")
	}
	return nil
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		return string(r[:59]) + "…"
	}
	return s
}

func blank(b []byte) bool { return strings.TrimSpace(string(b)) == "" }

// onlyComment reports whether b is empty or a trailing # comment.
func onlyComment(b []byte) bool {
	t := strings.TrimSpace(string(b))
	return t == "" || strings.HasPrefix(t, "#")
}

// --- value rendering that keeps the existing style ---------------------------

// render renders v as Nix. When it replaces an existing value, it keeps that
// value's style: a ”…” text block stays a block, a list written one item per
// line stays that way.
func render(v any, old *nixsrc.Binding, src []byte) string {
	if old == nil {
		return nixexpr.Value(v)
	}
	ind := nixsrc.LineIndent(src, old.NodeStart)
	if s, ok := v.(string); ok && old.IndentedString && blockSafe(s) {
		var b strings.Builder
		b.WriteString("''\n")
		for _, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
			if l != "" {
				b.WriteString(ind + "  " + l)
			}
			b.WriteString("\n")
		}
		b.WriteString(ind + "''")
		return b.String()
	}
	if l, ok := v.([]any); ok && old.MultiLine && len(l) > 0 {
		var b strings.Builder
		b.WriteString("[\n")
		for _, e := range l {
			b.WriteString(ind + "  " + nixexpr.Value(e) + "\n")
		}
		b.WriteString(ind + "]")
		return b.String()
	}
	return nixexpr.Value(v)
}

// --- Set -------------------------------------------------------------------

// Set sets option to v: replaces an existing fixed value (keeping a mkDefault /
// mkForce wrapper and the value's style), or inserts a new setting into the
// main module using a deterministic placement rule.
func Set(root, option string, v any) (*Plan, error) {
	segs := nixsrc.SplitPath(option)
	files, fd, err := scan(root, segs)
	if err != nil {
		return nil, err
	}
	switch {
	case len(fd.cover) > 0:
		h := fd.cover[0]
		return nil, fmt.Errorf("%s is set as a whole at %s (%s = %s); gennix cannot change part of it",
			option, h.where(), h.b.Path, short(h.b.Value))
	case len(fd.children) > 0:
		h := fd.children[0]
		return nil, fmt.Errorf("%s already has separate settings below it (e.g. %s at %s); set those individually",
			option, h.b.Path, h.where())
	case len(fd.exact) > 1:
		var where []string
		for _, h := range fd.exact {
			where = append(where, h.where())
		}
		return nil, fmt.Errorf("%s is set in more than one place: %s", option, strings.Join(where, ", "))
	case len(fd.exact) == 1:
		h := fd.exact[0]
		switch h.b.Kind {
		case nixsrc.PackageList:
			return nil, fmt.Errorf("%s is a package list; use pkg add / pkg rm", option)
		case nixsrc.Code:
			// one package reference (pkgs.linuxPackages_latest) is a value: it
			// may be replaced by another package
			_, isPkg := v.(nixexpr.Pkg)
			if !(isPkg && PkgRef(h.b.Value)) {
				return nil, fmt.Errorf("%s is computed by code at %s (%s); gennix does not change that automatically",
					option, h.where(), h.b.Detail)
			}
		}
		val := render(v, &h.b, h.f.Src)
		if err := nixsrc.Inert(val); err != nil {
			return nil, err
		}
		if strings.TrimSpace(h.b.Value) == val || strings.TrimSpace(h.b.Value) == nixexpr.Value(v) {
			return nil, nil // already set to this value
		}
		newSrc := splice(h.f.Src, h.b.Start, h.b.End, val)
		if err := validate(h.f.Path, newSrc); err != nil {
			return nil, err
		}
		return &Plan{File: h.f.Path, Old: h.f.Src, New: newSrc,
			Summary: fmt.Sprintf("%s: %s → %s", nixsrc.RenderPath(segs), short(h.b.Value), short(val))}, nil
	}

	f := files[0]
	if !f.HasBody {
		return nil, fmt.Errorf("could not find a place in %s to insert %s", f.Path, option)
	}
	if err := nixsrc.Inert(nixexpr.Value(v)); err != nil {
		return nil, err
	}
	newSrc := insert(f, segs, newValue(v))
	newSrc = fillIndent(newSrc)
	if err := validate(f.Path, newSrc); err != nil {
		return nil, err
	}
	return &Plan{File: f.Path, Old: f.Src, New: newSrc,
		Summary: fmt.Sprintf("%s = %s (new)", nixsrc.RenderPath(segs), short(nixexpr.Value(v)))}, nil
}

// insert places "path = value;" in f by these rules, in order:
//  1. inside the longest existing plain block for a prefix of the path
//     (services.pipewire = { … } receives jack.enable = true;);
//  2. after the last top-level setting that shares the longest prefix
//     (a new services.* line goes after the last services.* line);
//  3. before system.stateVersion when that is the last setting;
//  4. otherwise at the end of the module body.
func insert(f *nixsrc.File, segs []string, val string) []byte {
	body := f.Body
	inBody := func(pos uint) bool { return pos > body.Open && pos < body.Close }

	best := -1
	for i, blk := range f.Blocks {
		if len(blk.Segs) == 0 || !blk.Plain || len(blk.Segs) >= len(segs) || !nixsrc.HasPrefix(segs, blk.Segs) || !inBody(blk.Open) {
			continue
		}
		if best < 0 || len(blk.Segs) > len(f.Blocks[best].Segs) {
			best = i
		}
	}
	if best >= 0 {
		blk := f.Blocks[best]
		return insertInBlock(f.Src, blk, nixsrc.RenderPath(segs[len(blk.Segs):])+" = "+val+";")
	}

	line := nixsrc.RenderPath(segs) + " = " + val + ";"
	// top-level items of the body: leaf settings and nested blocks
	type item struct {
		segs     []string
		start    uint
		end      uint
		stateVer bool
	}
	var items []item
	nested := func(pos uint) bool {
		for _, blk := range f.Blocks {
			if len(blk.Segs) > 0 && pos > blk.Open && pos < blk.Close {
				return true
			}
		}
		return false
	}
	for _, b := range f.Bindings {
		if inBody(b.NodeStart) && !nested(b.NodeStart) {
			items = append(items, item{b.Segs, b.NodeStart, b.NodeEnd, b.Path == "system.stateVersion" || b.Path == "home.stateVersion"})
		}
	}
	for _, blk := range f.Blocks {
		if len(blk.Segs) > 0 && inBody(blk.NodeStart) && !nested(blk.NodeStart) {
			items = append(items, item{blk.Segs, blk.NodeStart, blk.NodeEnd, false})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].start < items[j].start })

	bestLen, after := 0, -1
	for i, it := range items {
		n := 0
		for n < len(it.segs) && n < len(segs) && it.segs[n] == segs[n] {
			n++
		}
		if n > 0 && n >= bestLen {
			bestLen, after = n, i
		}
	}
	if after >= 0 && !items[after].stateVer {
		it := items[after]
		if !ownLine(f.Src, it.start, it.end) { // e.g. a module on one line
			return splice(f.Src, it.end, it.end, " "+line)
		}
		end := nixsrc.LineEnd(f.Src, it.end)
		return splice(f.Src, end, end, "\n"+nixsrc.LineIndent(f.Src, it.start)+line)
	}
	if n := len(items); n > 0 && items[n-1].stateVer {
		// before system.stateVersion and before the comment that explains it
		it := items[n-1]
		if !ownLine(f.Src, it.start, it.end) {
			return splice(f.Src, it.start, it.start, line+" ")
		}
		ls := headingStart(f.Src, nixsrc.LineStart(f.Src, it.start))
		ind := nixsrc.LineIndent(f.Src, it.start)
		return splice(f.Src, ls, ls, ind+line+"\n")
	}
	return insertInBlock(f.Src, body, line)
}

// ownLine reports whether [start,end) stands on its own line(s).
func ownLine(src []byte, start, end uint) bool {
	return blank(src[nixsrc.LineStart(src, start):start]) && onlyComment(src[end:nixsrc.LineEnd(src, end)])
}

func insertInBlock(src []byte, blk nixsrc.Block, line string) []byte {
	ls := nixsrc.LineStart(src, blk.Close)
	if !blk.Inline && blank(src[ls:blk.Close]) {
		return splice(src, ls, ls, blk.Indent+line+"\n")
	}
	// one-line block: keep its spacing style ({a;} -> {a; b;}, { a; } -> { a; b; })
	if src[blk.Close-1] == ' ' {
		return splice(src, blk.Close, blk.Close, line+" ")
	}
	return splice(src, blk.Close, blk.Close, " "+line)
}

// headingStart moves pos (a line start) up over the comment lines directly above it.
func headingStart(src []byte, pos uint) uint {
	for pos > 0 {
		prev := nixsrc.LineStart(src, pos-1)
		if !strings.HasPrefix(strings.TrimSpace(string(src[prev:pos-1])), "#") {
			break
		}
		pos = prev
	}
	return pos
}

// --- Unset -----------------------------------------------------------------

// lineSpan widens [start,end) to whole lines when the binding stands on its own
// lines, taking a trailing comment along.
func lineSpan(src []byte, start, end uint) (uint, uint) {
	ls, le := nixsrc.LineStart(src, start), nixsrc.LineEnd(src, end)
	if blank(src[ls:start]) && onlyComment(src[end:le]) {
		return ls, min(le+1, uint(len(src)))
	}
	// inside a line: take one adjacent space along, preferring the one after
	if end < uint(len(src)) && src[end] == ' ' {
		end++
	} else if start > 0 && src[start-1] == ' ' {
		start--
	}
	return start, end
}

// orphanedComments extends a removal upwards over comment lines that only
// headed the removed setting (blank or block start above them, nothing but a
// blank line or block end below the removal).
func orphanedComments(src []byte, start, end uint) uint {
	top := start
	for top > 0 {
		prevEnd := top - 1
		prevStart := nixsrc.LineStart(src, prevEnd)
		t := strings.TrimSpace(string(src[prevStart:prevEnd]))
		if !strings.HasPrefix(t, "#") {
			break
		}
		top = prevStart
	}
	if top == start {
		return start
	}
	above := ""
	if top > 0 {
		above = strings.TrimSpace(string(src[nixsrc.LineStart(src, top-1) : top-1]))
	}
	below := strings.TrimSpace(string(src[end:nixsrc.LineEnd(src, end)]))
	// only when the removed setting formed a paragraph of its own (blank line
	// below); comments right before a closing brace may be commented-out code
	if (above == "" || strings.HasSuffix(above, "{")) && below == "" && end < uint(len(src)) {
		return top
	}
	return start
}

// Unset removes the binding of option (fixed values and package lists only),
// together with its trailing comment, a heading comment that would be left
// orphaned, and a block that becomes empty. A nil plan means it was not set.
func Unset(root, option string) (*Plan, error) {
	segs := nixsrc.SplitPath(option)
	files, fd, err := scan(root, segs)
	if err != nil {
		return nil, err
	}
	if len(fd.exact) == 0 {
		if p, err := unsetBlock(files, segs, option); p != nil || err != nil {
			return p, err
		}
		if len(fd.cover)+len(fd.children) > 0 {
			return nil, fmt.Errorf("%s is not a separate setting in your config", option)
		}
		return nil, nil
	}
	if len(fd.exact) > 1 {
		return nil, fmt.Errorf("%s is set in more than one place", option)
	}
	h := fd.exact[0]
	if h.b.Kind == nixsrc.Code {
		return nil, fmt.Errorf("%s at %s is code (%s); gennix does not remove that automatically", option, h.where(), h.b.Detail)
	}
	src := h.f.Src
	start, end := lineSpan(src, h.b.NodeStart, h.b.NodeEnd)
	start = orphanedComments(src, start, end)
	// a whole paragraph disappeared: do not leave two blank lines behind
	if start > 0 && end < uint(len(src)) && start == nixsrc.LineStart(src, start) &&
		blank(src[nixsrc.LineStart(src, start-1):start]) && blank(src[end:nixsrc.LineEnd(src, end)]) {
		end = min(nixsrc.LineEnd(src, end)+1, uint(len(src)))
	}
	newSrc := splice(src, start, end, "")

	// remove blocks that became empty, innermost first
	for range 4 {
		nf, err := nixsrc.ParseBytes(h.f.Path, newSrc)
		if err != nil {
			break
		}
		removed := false
		for _, blk := range nf.Blocks {
			if len(blk.Segs) == 0 || blk.NodeEnd == 0 || !nixsrc.HasPrefix(segs, blk.Segs) || !blank(newSrc[blk.Open+1:blk.Close]) {
				continue
			}
			s, e := lineSpan(newSrc, blk.NodeStart, blk.NodeEnd)
			newSrc = splice(newSrc, s, e, "")
			removed = true
			break
		}
		if !removed {
			break
		}
	}
	if err := validate(h.f.Path, newSrc); err != nil {
		return nil, err
	}
	return &Plan{File: h.f.Path, Old: src, New: newSrc,
		Summary: fmt.Sprintf("%s removed (NixOS default applies again)", nixsrc.RenderPath(segs))}, nil
}

// --- packages --------------------------------------------------------------

var pkgPath = []string{"environment", "systemPackages"}

// HomePackages is where Home Manager keeps a user's own packages.
var HomePackages = []string{"home", "packages"}

// Packages reads the packages from every package list in the config.
func Packages(root string) ([]string, error) { return PackagesAt(root, pkgPath) }

// PackagesAt reads the packages of the package lists at path.
func PackagesAt(root string, path []string) ([]string, error) {
	_, fd, err := scan(root, path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, h := range fd.exact {
		out = append(out, h.b.Items...)
	}
	return out, nil
}

// EditPackages installs (add) or removes packages in your own package lists.
// A package is removed from whichever list contains it; new packages go to the
// main module's list (or the first editable one), in that list's style. The
// result is one plan per changed file.
func EditPackages(root string, add, remove []string) ([]*Plan, []string, error) {
	return EditPackagesAt(root, pkgPath, add, remove)
}

// EditPackagesAt is EditPackages for the package lists at path.
func EditPackagesAt(root string, path, add, remove []string) ([]*Plan, []string, error) {
	for _, n := range add {
		// a name goes into the list as written: it must be a plain attribute path
		for _, s := range strings.Split(n, ".") {
			if !nixexpr.Ident(s) {
				return nil, nil, fmt.Errorf("%q is not a package name", n)
			}
		}
	}
	files, fd, err := scan(root, path)
	if err != nil {
		return nil, nil, err
	}
	var notes []string
	var lists []hit
	for _, h := range fd.exact {
		if h.b.Kind == nixsrc.PackageList {
			lists = append(lists, h)
		}
	}

	edits := map[*nixsrc.File][]edit{}
	var added, removed []string

	for _, n := range remove {
		done := false
		for _, h := range lists {
			i := slices.Index(h.b.Items, n)
			if i < 0 {
				continue
			}
			s, e := lineSpan(h.f.Src, h.b.ItemRanges[i][0], h.b.ItemRanges[i][1])
			edits[h.f] = append(edits[h.f], edit{s, e, ""})
			removed = append(removed, n)
			done = true
			break
		}
		if !done {
			notes = append(notes, n+" was not installed (or is installed by code gennix does not edit)")
		}
	}

	var toAdd []string
	installed, _ := PackagesAt(root, path)
	for _, n := range add {
		if slices.Contains(installed, n) || slices.Contains(toAdd, n) {
			notes = append(notes, n+" was already installed")
			continue
		}
		toAdd = append(toAdd, n)
	}
	if len(toAdd) > 0 {
		var target *hit
		for i := range lists {
			if lists[i].f == files[0] {
				target = &lists[i]
				break
			}
		}
		if target == nil && len(lists) > 0 {
			target = &lists[0]
		}
		switch {
		case target != nil:
			b := target.b
			src := target.f.Src
			names := make([]string, len(toAdd))
			for i, n := range toAdd {
				names[i] = b.ItemPrefix + n
			}
			if k := len(b.ItemRanges); k > 0 {
				last := b.ItemRanges[k-1]
				// after the last item, or after its trailing comment
				pos := last[1]
				if b.MultiLine {
					pos = nixsrc.LineEnd(src, last[1])
					if !onlyComment(src[last[1]:pos]) {
						pos = last[1]
					}
					ind := nixsrc.LineIndent(src, last[0])
					text := ""
					for _, n := range names {
						text += "\n" + ind + n
					}
					edits[target.f] = append(edits[target.f], edit{pos, pos, text})
				} else {
					edits[target.f] = append(edits[target.f], edit{pos, pos, " " + strings.Join(names, " ")})
				}
			} else {
				edits[target.f] = append(edits[target.f], edit{b.ListClose, b.ListClose, strings.Join(names, " ") + " "})
			}
			added = toAdd
		case len(fd.exact) > 0:
			h := fd.exact[0]
			return nil, nil, fmt.Errorf("the package list at %s is code (%s); gennix does not change that automatically", h.where(), h.b.Detail)
		default:
			f := files[0]
			if !f.HasBody {
				return nil, nil, fmt.Errorf("could not find a place in %s for a package list", f.Path)
			}
			newSrc := insert(f, path, "with pkgs; [ "+strings.Join(toAdd, " ")+" ]")
			if err := validate(f.Path, newSrc); err != nil {
				return nil, nil, err
			}
			return []*Plan{{File: f.Path, Old: f.Src, New: newSrc, Summary: "installed: " + strings.Join(toAdd, " ") + " (new package list)"}}, notes, nil
		}
	}

	var plans []*Plan
	for f, es := range edits {
		newSrc := applyEdits(slices.Clone(f.Src), es)
		if err := validate(f.Path, newSrc); err != nil {
			return nil, nil, err
		}
		var parts []string
		var fileAdded, fileRemoved []string
		for _, n := range added {
			if f == files[0] || len(lists) > 0 && lists[0].f == f {
				fileAdded = append(fileAdded, n)
			}
		}
		for _, n := range removed {
			for _, h := range lists {
				if h.f == f && slices.Contains(h.b.Items, n) {
					fileRemoved = append(fileRemoved, n)
					break
				}
			}
		}
		if len(fileAdded) > 0 && slices.ContainsFunc(es, func(e edit) bool { return e.text != "" }) {
			parts = append(parts, "installed: "+strings.Join(fileAdded, " "))
		}
		if len(fileRemoved) > 0 {
			parts = append(parts, "removed: "+strings.Join(fileRemoved, " "))
		}
		plans = append(plans, &Plan{File: f.Path, Old: f.Src, New: newSrc, Summary: strings.Join(parts, "; ")})
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].File < plans[j].File })
	return plans, notes, nil
}

// SetExpr sets option to a Nix expression written as-is (e.g. import ./home.nix).
// Like Set it replaces an existing setting or inserts a new one.
func SetExpr(root, option, expr string) (*Plan, error) {
	segs := nixsrc.SplitPath(option)
	files, fd, err := scan(root, segs)
	if err != nil {
		return nil, err
	}
	if len(fd.cover)+len(fd.children) > 0 || len(fd.exact) > 1 {
		return nil, fmt.Errorf("%s is already set in a way gennix cannot replace", option)
	}
	if len(fd.exact) == 1 {
		h := fd.exact[0]
		if strings.TrimSpace(h.b.Value) == expr {
			return nil, nil
		}
		newSrc := splice(h.f.Src, h.b.Start, h.b.End, expr)
		if err := validate(h.f.Path, newSrc); err != nil {
			return nil, err
		}
		return &Plan{File: h.f.Path, Old: h.f.Src, New: newSrc, Summary: fmt.Sprintf("%s = %s", option, short(expr))}, nil
	}
	f := files[0]
	if !f.HasBody {
		return nil, fmt.Errorf("could not find a place in %s to insert %s", f.Path, option)
	}
	newSrc := insert(f, segs, expr)
	if err := validate(f.Path, newSrc); err != nil {
		return nil, err
	}
	return &Plan{File: f.Path, Old: f.Src, New: newSrc, Summary: fmt.Sprintf("%s = %s (new)", nixsrc.RenderPath(segs), short(expr))}, nil
}

// AddImport adds expr to the main module's imports list (creating the list
// when there is none), in the list's own layout.
func AddImport(root, expr string) (*Plan, error) {
	f, err := nixsrc.Parse(root)
	if err != nil {
		return nil, err
	}
	var newSrc []byte
	switch {
	case f.HasImports && len(f.ImportItems) > 0:
		last := f.ImportItems[len(f.ImportItems)-1]
		if strings.Contains(string(f.Src[f.ImportItems[0][0]:f.ImportsClose]), "\n") {
			end := nixsrc.LineEnd(f.Src, last[1])
			if !onlyComment(f.Src[last[1]:end]) {
				end = last[1]
			}
			newSrc = splice(f.Src, end, end, "\n"+nixsrc.LineIndent(f.Src, last[0])+expr)
		} else {
			newSrc = splice(f.Src, last[1], last[1], " "+expr)
		}
	case f.HasImports:
		newSrc = splice(f.Src, f.ImportsClose, f.ImportsClose, expr+" ")
	case f.HasBody:
		newSrc = insertInBlock(f.Src, f.Body, "imports = [ "+expr+" ];")
	default:
		return nil, fmt.Errorf("could not find a place in %s for imports", root)
	}
	if err := validate(f.Path, newSrc); err != nil {
		return nil, err
	}
	return &Plan{File: f.Path, Old: f.Src, New: newSrc, Summary: "import " + short(expr)}, nil
}

// InsertInto adds a line to the block for blockSegs in file (e.g. a new flake
// input into inputs = { … }).
func InsertInto(file string, blockSegs []string, line string) (*Plan, error) {
	f, err := nixsrc.Parse(file)
	if err != nil {
		return nil, err
	}
	for _, blk := range f.Blocks {
		if nixsrc.Equal(blk.Segs, blockSegs) {
			newSrc := insertInBlock(f.Src, blk, line)
			if err := validate(f.Path, newSrc); err != nil {
				return nil, err
			}
			return &Plan{File: f.Path, Old: f.Src, New: newSrc, Summary: "add " + short(line)}, nil
		}
	}
	return nil, fmt.Errorf("%s has no %s block", file, nixsrc.RenderPath(blockSegs))
}

// unsetBlock removes a whole block, e.g. i18n.extraLocaleSettings = { … };,
// when that block is the option (its settings all go back to the default).
// Blocks with computed values inside are left alone.
func unsetBlock(files []*nixsrc.File, segs []string, option string) (*Plan, error) {
	for _, f := range files {
		for _, blk := range f.Blocks {
			if blk.NodeEnd == 0 || !blk.Plain || len(blk.Segs) != len(segs) || !nixsrc.HasPrefix(blk.Segs, segs) {
				continue
			}
			for _, b := range f.Bindings {
				if b.NodeStart > blk.Open && b.NodeEnd < blk.Close && b.Kind == nixsrc.Code {
					return nil, fmt.Errorf("%s contains code (%s at line %d); gennix does not remove that automatically", option, b.Path, b.Line)
				}
			}
			src := f.Src
			start, end := lineSpan(src, blk.NodeStart, blk.NodeEnd)
			start = orphanedComments(src, start, end)
			if start > 0 && end < uint(len(src)) && start == nixsrc.LineStart(src, start) &&
				blank(src[nixsrc.LineStart(src, start-1):start]) && blank(src[end:nixsrc.LineEnd(src, end)]) {
				end = min(nixsrc.LineEnd(src, end)+1, uint(len(src)))
			}
			newSrc := splice(src, start, end, "")
			if err := validate(f.Path, newSrc); err != nil {
				return nil, err
			}
			return &Plan{File: f.Path, Old: src, New: newSrc, Summary: fmt.Sprintf("%s removed (all its settings go back to the NixOS default)", option)}, nil
		}
	}
	return nil, nil
}

// EnsureArg adds name to a module's arguments ({ config, ... }: becomes
// { config, pkgs, ... }:) when the module takes arguments and lacks it.
func EnsureArg(src []byte, name string) []byte {
	f, err := nixsrc.ParseBytes("module.nix", src)
	if err != nil || !f.HasFormals {
		return src
	}
	for _, a := range f.Formals {
		if a == name {
			return src
		}
	}
	// where people put it: before the "..." ({ config, pkgs, ... }), on a line
	// of its own when the arguments are one per line; else at the end
	open := int(f.FormalsOpen)
	end := bytes.IndexByte(src[open:], '}')
	if end < 0 {
		return src
	}
	end += open
	formals := src[open:end]
	if dots := bytes.Index(formals, []byte("...")); dots >= 0 {
		at := open + dots
		ins := name + ", "
		if bytes.Contains(formals, []byte("\n")) {
			ins = name + ",\n" + nixsrc.LineIndent(src, uint(at))
		}
		return splice(src, uint(at), uint(at), ins)
	}
	at := open + len(bytes.TrimRight(formals, " \t\n"))
	return splice(src, uint(at), uint(at), ", "+name)
}

var pkgRefOnly = regexp.MustCompile(`^pkgs\.[A-Za-z0-9_'.-]+$`)

// PkgRef reports whether a value is exactly one package reference.
func PkgRef(value string) bool { return pkgRefOnly.MatchString(strings.TrimSpace(value)) }

// indentMark stands for the indentation of the line a new binding lands on;
// fillIndent replaces it once that is known.
const indentMark = "\x01"

// newValue renders a new value; an attribute set of two or more entries is
// written one entry per line, as people write it:
//
//	i18n.extraLocaleSettings = {
//	  LC_ADDRESS = "en_IE.UTF-8";
//	  …
//	};
func newValue(v any) string {
	m, ok := v.(map[string]any)
	if !ok || len(m) < 2 {
		return nixexpr.Value(v)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("{\n")
	for _, k := range keys {
		// a set with a single setting inside is written as a path, as people
		// do: openssh.authorizedKeys.keys = [ … ];
		segs, val := []string{k}, m[k]
		for {
			inner, ok := val.(map[string]any)
			if !ok || len(inner) != 1 {
				break
			}
			for kk, vv := range inner {
				segs, val = append(segs, kk), vv
			}
		}
		b.WriteString(indentMark + "  " + nixsrc.RenderPath(segs) + " = " + nixexpr.Value(val) + ";\n")
	}
	b.WriteString(indentMark + "}")
	return b.String()
}

func fillIndent(src []byte) []byte {
	i := bytes.Index(src, []byte(indentMark))
	if i < 0 {
		return src
	}
	// the line holding the opening brace, just before the first mark
	open := bytes.LastIndexByte(src[:i-1], '\n') + 1
	ind := nixsrc.LineIndent(src, uint(open))
	return bytes.ReplaceAll(src, []byte(indentMark), []byte(ind))
}

// blockSafe: s reads back from a ”…” block exactly as it is. Nix ends the
// block's text with a newline and strips the indentation all lines share
// (spaces only), so s must end with a newline, have a line that starts
// without a space, and have no tabs or carriage returns at line starts. Text
// with ${ or ” in it is written as "…" instead: escapes in a block are easy
// to get wrong, and a wrong one turns text into code.
func blockSafe(s string) bool {
	if !strings.HasSuffix(s, "\n") || strings.Contains(s, "\r") || strings.Contains(s, "${") || strings.Contains(s, "''") {
		return false
	}
	flush := false
	for _, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if strings.HasPrefix(l, "\t") {
			return false
		}
		flush = flush || !strings.HasPrefix(l, " ")
	}
	return flush
}
