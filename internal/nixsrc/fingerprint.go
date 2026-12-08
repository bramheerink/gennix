package nixsrc

import (
	"os"
	"path/filepath"
	"strings"

	nix "gennix/internal/tsnix"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Fingerprint is what a Nix file means for an evaluation, without what
// cannot change the result: comments, spaces, line breaks and indentation.
// Two files with the same Tokens evaluate the same, given the same files
// they refer to (Paths) and nothing from outside (Impure).
type Fingerprint struct {
	// Tokens: every token outside comments, separated; strings and ''…''
	// blocks as written (their spaces and indentation are part of the value)
	Tokens []byte
	// Paths: the files and folders the code names (./x.nix, ../y, /etc/z,
	// ~/w, "/abs" given to readFile and friends), resolved to absolute paths
	Paths []string
	// Search: <name> lookups through the Nix search path (<nixpkgs>)
	Search []string
	// Impure: why the result may change without any file changing
	// (builtins.fetchGit without a rev, getEnv, currentTime, a path built
	// at evaluation time, …)
	Impure []string
	// HasError: the file does not parse; its bytes count as they are
	HasError bool
}

// eval-time functions whose result depends on the world, unless pinned
var fetchers = map[string]bool{"fetchGit": true, "fetchTarball": true, "fetchurl": true, "fetchTree": true,
	"fetchMercurial": true, "getFlake": true, "fetchClosure": true}

// eval-time functions that read a file or folder named by their argument
var readers = map[string]bool{"readFile": true, "readDir": true, "pathExists": true, "import": true,
	"hashFile": true, "path": true, "filterSource": true, "readFileType": true}

// FingerprintOf computes the fingerprint of a Nix file (path resolves its
// relative paths).
func FingerprintOf(path string, src []byte) (Fingerprint, error) {
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(sitter.NewLanguage(nix.GetLanguage())); err != nil {
		return Fingerprint{}, err
	}
	tree := p.Parse(src, nil)
	if tree == nil {
		return Fingerprint{Tokens: src, HasError: true}, nil
	}
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() {
		// a file Nix cannot read either: its bytes decide
		return Fingerprint{Tokens: src, HasError: true}, nil
	}
	fw := &fpWalker{src: src, dir: filepath.Dir(path)}
	fw.walk(root, true)
	return fw.fp, nil
}

type fpWalker struct {
	src []byte
	dir string
	fp  Fingerprint
}

func (fw *fpWalker) text(n *sitter.Node) string { return string(fw.src[n.StartByte():n.EndByte()]) }

func (fw *fpWalker) tok(kind, text string) {
	fw.fp.Tokens = append(fw.fp.Tokens, kind...)
	fw.fp.Tokens = append(fw.fp.Tokens, 0)
	fw.fp.Tokens = append(fw.fp.Tokens, text...)
	fw.fp.Tokens = append(fw.fp.Tokens, 0)
}

// walk adds n's tokens (when tokens) and records paths and impurities.
func (fw *fpWalker) walk(n *sitter.Node, tokens bool) {
	switch n.Kind() {
	case "comment":
		return
	case "string_expression", "indented_string_expression":
		if tokens {
			fw.tok(n.Kind(), fw.text(n))
		}
		fw.children(n, false) // interpolations can still name paths
		return
	case "path_expression", "hpath_expression":
		if tokens {
			fw.tok(n.Kind(), fw.text(n))
		}
		fw.pathNode(n)
		return
	case "spath_expression":
		if tokens {
			fw.tok(n.Kind(), fw.text(n))
		}
		fw.fp.Search = append(fw.fp.Search, strings.Trim(fw.text(n), "<>"))
		return
	case "apply_expression":
		fw.apply(n)
	case "select_expression", "variable_expression":
		switch strings.TrimPrefix(fw.text(n), "builtins.") {
		case "currentTime", "getEnv":
			fw.impure(n, "uses "+fw.text(n))
		}
	}
	if n.ChildCount() == 0 {
		if tokens {
			fw.tok(n.Kind(), fw.text(n))
		}
		return
	}
	fw.children(n, tokens)
}

func (fw *fpWalker) children(n *sitter.Node, tokens bool) {
	for i := uint(0); i < n.ChildCount(); i++ {
		fw.walk(n.Child(i), tokens)
	}
}

func (fw *fpWalker) impure(n *sitter.Node, why string) {
	line := strings.Count(string(fw.src[:n.StartByte()]), "\n") + 1
	fw.fp.Impure = append(fw.fp.Impure, why+" (line "+itoa(line)+")")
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
		fw.fp.Paths = append(fw.fp.Paths, filepath.Join(home, t[2:]))
		return
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(fw.dir, t)
	}
	fw.fp.Paths = append(fw.fp.Paths, filepath.Clean(t))
}

// apply checks calls of eval-time functions: an unpinned fetch is impure, a
// reader given an absolute path in a string names that path.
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
	a := fw.text(arg)
	switch {
	case fetchers[name]:
		pinned := strings.Contains(a, "rev") || strings.Contains(a, "sha256") || strings.Contains(a, "hash") ||
			strings.Contains(a, "narHash") || strings.Contains(a, "?ref=") && strings.Contains(a, "rev=")
		if !pinned {
			fw.impure(n, name+" without a fixed version")
		}
	case readers[name]:
		if arg.Kind() == "string_expression" && !strings.Contains(a, "${") {
			if p := strings.Trim(a, `"`); filepath.IsAbs(p) {
				fw.fp.Paths = append(fw.fp.Paths, filepath.Clean(p))
			}
		}
	case name == "getEnv" || name == "currentTime":
		fw.impure(n, "uses "+name)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
