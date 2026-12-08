package nixsrc

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	nix "gennix/internal/tsnix"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Refs is what a Nix file reads besides its own bytes. The rebuild check
// hashes the file byte for byte (a comment can matter: copySystemConfiguration
// and "${./.}" put the source itself into the system) and uses Refs to know
// what else to hash, and what it cannot hash at all.
type Refs struct {
	// Paths: the files and folders the code names (./x.nix, ../y, /etc/z,
	// ~/w, "/abs" given to readFile and friends), resolved to absolute paths
	Paths []string
	// Search: <name> lookups through the Nix search path (<nixpkgs>)
	Search []string
	// Impure: why the result may change without any file changing
	// (builtins.fetchGit without a rev, getEnv, currentTime, a path built
	// at evaluation time, a fetcher passed around under another name, …)
	Impure []string
	// HasError: the file does not parse; its references are unknown
	HasError bool
}

// eval-time functions whose result depends on the world, unless pinned
var fetchers = map[string]bool{"fetchGit": true, "fetchTarball": true, "fetchurl": true, "fetchTree": true,
	"fetchMercurial": true, "getFlake": true, "fetchClosure": true}

// the attributes that pin a fetch to one exact content
var pins = map[string]bool{"rev": true, "sha256": true, "hash": true, "narHash": true}

// eval-time functions that read a file or folder named by their argument
var readers = map[string]bool{"readFile": true, "readDir": true, "pathExists": true, "import": true,
	"hashFile": true, "path": true, "filterSource": true, "readFileType": true}

// RefsOf finds what the Nix file at path (which resolves its relative
// paths) reads besides itself.
func RefsOf(path string, src []byte) (Refs, error) {
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(sitter.NewLanguage(nix.GetLanguage())); err != nil {
		return Refs{}, err
	}
	tree := p.Parse(src, nil)
	if tree == nil {
		return Refs{HasError: true}, nil
	}
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() {
		// Nix cannot read it either: evaluating it fails, whatever it names
		return Refs{HasError: true}, nil
	}
	fw := &fpWalker{src: src, dir: filepath.Dir(path)}
	fw.walk(root)
	return fw.r, nil
}

type fpWalker struct {
	src []byte
	dir string
	r   Refs
}

func (fw *fpWalker) text(n *sitter.Node) string { return string(fw.src[n.StartByte():n.EndByte()]) }

// walk records the paths, search paths and impurities below n.
func (fw *fpWalker) walk(n *sitter.Node) {
	switch n.Kind() {
	case "comment":
		return
	case "path_expression", "hpath_expression":
		fw.pathNode(n)
		return
	case "spath_expression":
		fw.r.Search = append(fw.r.Search, strings.Trim(fw.text(n), "<>"))
		return
	case "apply_expression":
		fw.apply(n)
	case "select_expression", "variable_expression":
		name := strings.TrimPrefix(fw.text(n), "builtins.")
		switch {
		case name == "currentTime" || name == "getEnv":
			fw.impure(n, "uses "+fw.text(n))
		case fetchers[name] && !fw.calledDirectly(n):
			// f = builtins.fetchGit; f { … } cannot be checked for a pin
			fw.impure(n, "passes "+fw.text(n)+" around; gennix cannot see what it fetches")
		}
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		fw.walk(n.Child(i))
	}
}

// calledDirectly: n is the function of an application (fetchGit { … }).
func (fw *fpWalker) calledDirectly(n *sitter.Node) bool {
	p := n.Parent()
	if p == nil || p.Kind() != "apply_expression" {
		return false
	}
	fn := p.ChildByFieldName("function")
	return fn != nil && fn.StartByte() == n.StartByte() && fn.EndByte() == n.EndByte()
}

func (fw *fpWalker) impure(n *sitter.Node, why string) {
	line := strings.Count(string(fw.src[:n.StartByte()]), "\n") + 1
	fw.r.Impure = append(fw.r.Impure, why+" (line "+strconv.Itoa(line)+")")
}

// pathNode records a path literal; one with ${…} in it is only known when
// it stays inside this file's folder (which is hashed as a whole).
func (fw *fpWalker) pathNode(n *sitter.Node) {
	t := fw.text(n)
	if i := strings.Index(t, "${"); i >= 0 {
		static := t[:i]
		if strings.HasPrefix(static, "./") && !strings.Contains(static, "..") {
			return
		}
		fw.impure(n, "builds the path "+t+" while evaluating")
		return
	}
	if strings.HasPrefix(t, "~/") {
		home, _ := os.UserHomeDir()
		fw.r.Paths = append(fw.r.Paths, filepath.Join(home, t[2:]))
		return
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(fw.dir, t)
	}
	fw.r.Paths = append(fw.r.Paths, filepath.Clean(t))
}

// apply checks calls of eval-time functions: a fetch that is not pinned to
// one content is impure, a reader given an absolute path in a string names
// that path.
func (fw *fpWalker) apply(n *sitter.Node) {
	fn := n.ChildByFieldName("function")
	arg := n.ChildByFieldName("argument")
	if fn == nil || arg == nil {
		return
	}
	name := fw.text(fn)
	if i := strings.LastIndex(name, "."); i >= 0 {
		if !strings.HasPrefix(name, "builtins.") {
			return // pkgs.fetchurl and friends need a hash: fixed output
		}
		name = name[i+1:]
	}
	switch {
	case fetchers[name]:
		if !fw.pinned(arg) {
			fw.impure(n, name+" without a fixed version")
		}
	case readers[name]:
		if arg.Kind() == "string_expression" && !hasKind(arg, "interpolation") {
			if p := fw.text(arg); len(p) > 2 && filepath.IsAbs(p[1:len(p)-1]) {
				fw.r.Paths = append(fw.r.Paths, filepath.Clean(p[1:len(p)-1]))
			}
		}
	case name == "getEnv" || name == "currentTime":
		fw.impure(n, "uses "+name)
	}
}

// pinned: the fetch names one exact content. An attribute set needs a
// rev, hash, sha256 or narHash attribute of its own (not merely the word
// somewhere in a URL); a URL string needs rev= or narHash= in its query.
func (fw *fpWalker) pinned(arg *sitter.Node) bool {
	switch arg.Kind() {
	case "attrset_expression", "rec_attrset_expression":
		set := firstNonComment(arg)
		if set == nil {
			return false
		}
		for j := uint(0); j < set.NamedChildCount(); j++ {
			kv := set.NamedChild(j)
			if kv.Kind() != "binding" {
				continue
			}
			if ap := kv.ChildByFieldName("attrpath"); ap != nil && pins[fw.text(ap)] {
				return true
			}
		}
		return false
	case "string_expression":
		if hasKind(arg, "interpolation") {
			return false
		}
		s := fw.text(arg)
		q := s[strings.Index(s, "?")+1:]
		if !strings.Contains(s, "?") {
			return false
		}
		for _, kv := range strings.Split(strings.Trim(q, `"`), "&") {
			if k, _, _ := strings.Cut(kv, "="); k == "rev" || k == "narHash" {
				return true
			}
		}
		return false
	case "parenthesized_expression":
		if c := arg.NamedChild(0); c != nil {
			return fw.pinned(c)
		}
	}
	return false
}
