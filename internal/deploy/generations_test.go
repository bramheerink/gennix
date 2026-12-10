package deploy

import (
	"strings"
	"testing"
)

func TestParseGenerations(t *testing.T) {
	a := "/nix/store/0123456789abcdfghijklmnpqrsvwxyz-nixos-system-nuc-26.11"
	b := "/nix/store/zyxwvsrqpnmlkjihgfdcba9876543210-nixos-system-nuc-26.11"
	k := "/nix/store/0123456789abcdfghijklmnpqrsvwxyz-linux-7.3.7/bzImage"
	out := "running " + a + "\n" +
		"gen\t12\t1765372284\t" + a + "\t26.11.1344\t" + k + "\tgennix:nuc:74a00afa\tdefault\n" +
		"gen\t11\t1765367284\t" + b + "\t26.11\x1b]0;evil\x07.1\t" + k + "\tgennix:nuc:\x1b[2J58c44923\t\n" +
		"gen\t10\t1765367000\t/etc/passwd\t26.11\t" + k + "\tx\t\n" + // not a store path
		"gen\t9\t1765367000\t" + b + "; rm -rf /\t26.11\t" + k + "\tx\t\n" +
		"gen\tx\t1\t" + a + "\t\t\t\t\n" + // not a number
		"garbage line\n"
	gens := parseGenerations([]byte(out))
	if len(gens) != 2 {
		t.Fatalf("want 2 generations, got %d: %+v", len(gens), gens)
	}
	g := gens[0]
	if g.Number != 12 || g.Path != a || !g.Running || !g.Default || g.Kernel != "7.3.7" || g.Revision != "gennix:nuc:74a00afa" || g.When.Unix() != 1765372284 {
		t.Errorf("generation 12: %+v", g)
	}
	g = gens[1]
	if g.Number != 11 || g.Running || g.Default {
		t.Errorf("generation 11: %+v", g)
	}
	for _, s := range []string{g.NixOS, g.Revision} {
		if strings.ContainsAny(s, "\x1b\x07") {
			t.Errorf("control characters kept: %q", s)
		}
	}
}

func TestSystemAccess(t *testing.T) {
	m := &Machine{Remote: "root@nuc", RootKeys: []string{nucKey + " deploy"}}
	offered := []string{nucKey}
	ok := &sysView{sshd: true, rootKeys: []string{nucKey + " other"}, sshPorts: []int{22}, permitRoot: "prohibit-password"}
	if f := systemAccess(m, ok, offered, 22); Blocked(f, false) {
		t.Errorf("a generation with SSH and the key was blocked: %v", f)
	}
	for name, v := range map[string]*sysView{
		"no sshd":    {rootKeys: []string{nucKey}},
		"no key":     {sshd: true},
		"no root":    {sshd: true, rootKeys: []string{nucKey}, permitRoot: "no"},
		"other port": {sshd: true, rootKeys: []string{nucKey}, sshPorts: []int{2222}},
	} {
		if f := systemAccess(m, v, offered, 22); !Blocked(f, true) {
			t.Errorf("%s: not blocked: %v", name, f)
		}
	}
}
