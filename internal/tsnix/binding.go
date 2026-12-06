// Package tsnix vendors the tree-sitter grammar for Nix
// (github.com/nix-community/tree-sitter-nix, revision 5c5a01a, MIT license, see
// LICENSE). It is vendored because the packaged grammar predates support for
// trailing commas in function arguments ({ a, b, }:), which made many
// real-world configurations unparseable.
//
// To update: copy src/parser.c, src/scanner.c and src/tree_sitter/ from a new
// upstream revision and update the revision above.
package tsnix

//#cgo CFLAGS: -std=c11 -fPIC -I${SRCDIR}
//#include "tree_sitter/parser.h"
//const TSLanguage *tree_sitter_nix(void);
import "C"
import "unsafe"

// GetLanguage returns the TSLanguage pointer for go-tree-sitter's NewLanguage.
func GetLanguage() unsafe.Pointer { return unsafe.Pointer(C.tree_sitter_nix()) }
