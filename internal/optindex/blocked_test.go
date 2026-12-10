package optindex

import (
	"strings"
	"testing"
)

func TestBlocks(t *testing.T) {
	bs := parseBlocks("# header\nservice\tservices.foo\tservices.foo.password\tfoo.nix:1 no file option\nsetting\tservices.bar.smtp.password\t\tbar.nix:2 smtp only\nalternative\tservices.foo\tservices.qux\tQux does the same safely.\nnot-secret\tservices.foo.credentials\t\tpath\n")
	for _, c := range []struct {
		name  string
		block bool
	}{
		{"services.foo.enable", true},
		{"services.foo.settings.port", true},
		{"services.foo", true},
		{"services.foobar.enable", false},
		{"services.bar.smtp.password", true},
		{"services.bar.enable", false},
	} {
		if _, ok := blockIn(bs, c.name); ok != c.block {
			t.Errorf("%s: blocked %v, want %v", c.name, ok, c.block)
		}
	}
	b, _ := blockIn(bs, "services.foo.enable")
	if !b.Allows("services.foo.enable", false) || b.Allows("services.foo.enable", true) || b.Allows("services.foo.port", 80) || !b.Allows("services.foo.port", nil) {
		t.Error("only turning off or leaving out is allowed")
	}
	if e := b.Explain(); !strings.Contains(e, "security") || !strings.Contains(e, IssuesURL) || !strings.Contains(e, "services.foo.password") || !strings.Contains(e, "Instead: Qux does the same safely. (services.qux)") {
		t.Errorf("explanation: %s", e)
	}
}
