package nixsrc

import (
	"fmt"

	nix "gennix/internal/tsnix"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Inert checks that a rendered value is data and nothing else: strings
// without ${…}, numbers, lists, attribute sets and package references
// (pkgs.x). Every value gennix writes passes through it, so a mistake in
// quoting can never turn text into code that runs while checking.
func Inert(value string) error {
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(sitter.NewLanguage(nix.GetLanguage())); err != nil {
		return err
	}
	src := []byte("{ x = " + value + "; }")
	tree := p.Parse(src, nil)
	if tree == nil {
		return fmt.Errorf("internal error: could not read the value back")
	}
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() {
		return fmt.Errorf("internal error: the value is not valid Nix; nothing was changed")
	}
	var bad string
	var walk func(n *sitter.Node)
	walk = func(n *sitter.Node) {
		if bad != "" {
			return
		}
		switch n.Kind() {
		case "interpolation", "apply_expression", "function_expression", "let_expression", "with_expression",
			"assert_expression", "if_expression", "path_expression", "hpath_expression", "spath_expression", "inherit", "inherit_from":
			bad = n.Kind()
			return
		case "select_expression":
			// pkgs.<attr path>: the only reference a value may hold
			if e := n.ChildByFieldName("expression"); e == nil || e.Kind() != "variable_expression" || string(src[e.StartByte():e.EndByte()]) != "pkgs" {
				bad = "select_expression"
				return
			}
			if a := n.ChildByFieldName("attrpath"); a != nil && hasKind(a, "interpolation") {
				bad = "interpolation"
			}
			return // the variable pkgs itself is fine
		case "variable_expression":
			switch string(src[n.StartByte():n.EndByte()]) {
			case "true", "false", "null":
			default:
				bad = "a variable"
				return
			}
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(root)
	if bad != "" {
		return fmt.Errorf("internal error: the value would contain code (%s), not data; nothing was changed", bad)
	}
	return nil
}
