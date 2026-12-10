package optindex

import (
	_ "embed"
	"strings"
	"sync"
)

// IssuesURL is where people report a block that is no longer right.
const IssuesURL = "https://github.com/bramheerink/gennix/issues"

// blocked.tsv lists what gennix turns off for security: services that only
// work with a secret NixOS takes as plain text (so it ends up in the
// world-readable Nix store), and single such settings of services that work
// without them. Each line was checked against the NixOS module source:
//
//	service<TAB>services.foo<TAB>services.foo.password<TAB>evidence
//	setting<TAB>services.bar.smtp.password<TAB><TAB>evidence
//	not-secret<TAB>services.baz.credentials<TAB><TAB>evidence (a path, no warning)
//	alternative<TAB>services.foo<TAB>services.qux, pkg<TAB>what to use instead
//
//go:embed blocked.tsv
var blockedTSV string

// Block is one entry of blocked.tsv.
type Block struct {
	Name    string // the service (all settings below it) or the single setting
	Secret  string // for a service: the setting that needs the secret
	Whole   bool   // the whole service, not one setting
	Instead string // what to use instead, in plain words (alternative lines)
}

var blocks = sync.OnceValue(func() []Block { return parseBlocks(blockedTSV) })

// notSecrets: names that look like a secret but hold a path or an identifier.
var notSecrets = sync.OnceValue(func() map[string]bool {
	m := map[string]bool{}
	for _, l := range strings.Split(blockedTSV, "\n") {
		if f := strings.Split(l, "\t"); len(f) > 1 && f[0] == "not-secret" {
			m[f[1]] = true
		}
	}
	return m
})

func parseBlocks(tsv string) []Block {
	var bs []Block
	for _, l := range strings.Split(tsv, "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 2 || strings.HasPrefix(l, "#") || (f[0] != "service" && f[0] != "setting") {
			continue
		}
		b := Block{Name: f[1], Whole: f[0] == "service"}
		if len(f) > 2 {
			b.Secret = f[2]
		}
		bs = append(bs, b)
	}
	for _, l := range strings.Split(tsv, "\n") {
		if f := strings.Split(l, "\t"); len(f) >= 4 && f[0] == "alternative" {
			for i := range bs {
				if bs[i].Name == f[1] {
					bs[i].Instead = f[3] + " (" + f[2] + ")"
				}
			}
		}
	}
	return bs
}

// BlockOf reports whether gennix refuses to turn on or set the option.
func BlockOf(name string) (Block, bool) { return blockIn(blocks(), name) }

func blockIn(bs []Block, name string) (Block, bool) {
	for _, b := range bs {
		if name == b.Name || b.Whole && strings.HasPrefix(name, b.Name+".") {
			return b, true
		}
	}
	return Block{}, false
}

// Explain is the text shown wherever the block stops a change.
func (b Block) Explain() string {
	why := "every user and program on this machine could read it (the Nix store is world-readable), and it would stay in the configuration's version history"
	more := " Why: gennix help secrets. If this is no longer right (for example because NixOS added a safe way to pass the secret), please open an issue: " + IssuesURL
	if b.Whole {
		return b.Name + " is turned off in gennix for security reasons. It needs a secret (" + b.Secret + ") that NixOS can only take as plain text: " +
			why + ". You can find it and read about it here, but gennix will not turn it on or change its settings." + b.insteadText() + more
	}
	return b.Name + " is turned off in gennix for security reasons. NixOS can only take this secret as plain text: " +
		why + ". The rest of the service works without it." + more
}

// Allows reports whether a value may still be written to a blocked option:
// turning the service off, or nothing at all, is always fine.
func (b Block) Allows(name string, v any) bool {
	return v == nil || v == false && strings.HasSuffix(name, ".enable")
}

func (b Block) insteadText() string {
	if b.Instead == "" {
		return ""
	}
	return " Instead: " + b.Instead
}
