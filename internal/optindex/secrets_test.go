package optindex

import (
	"strings"
	"testing"
)

func TestSecretWarning(t *testing.T) {
	ix := FromOptions("test", []Option{
		{Name: "services.foo.password", Type: "null or string"},
		{Name: "services.foo.passwordFile", Type: "null or absolute path"},
		{Name: "services.bar.settings.token", Type: "string"},
		{Name: "services.bar.environmentFile", Type: "null or absolute path"},
		{Name: "services.baz.secret", Type: "string"},
		{Name: "users.users.<name>.password", Type: "null or string"},
		{Name: "networking.wireless.networks.<name>.psk", Type: "null or string"},
		{Name: "services.foo.enable", Type: "boolean"},
		{Name: "services.qux.tokenFile", Type: "absolute path"},
	})
	cases := []struct{ name, want string }{
		{"services.foo.password", "services.foo.passwordFile"},
		{"services.bar.settings.token", "services.bar.environmentFile"},
		{"services.baz.secret", "no file variant"},
		{"users.users.<name>.password", "hashedPasswordFile"},
		{"networking.wireless.networks.<name>.psk", "secretsFile"},
	}
	for _, c := range cases {
		o, _ := ix.Lookup(c.name)
		w := ix.SecretWarning(o)
		if !strings.Contains(w, "readable by every user") || !strings.Contains(w, c.want) || !strings.Contains(w, "gennix help secrets") {
			t.Errorf("%s: warning %q, want it to mention %q", c.name, w, c.want)
		}
	}
	for _, n := range []string{"services.foo.enable", "services.foo.passwordFile", "services.qux.tokenFile"} {
		o, _ := ix.Lookup(n)
		if w := ix.SecretWarning(o); w != "" {
			t.Errorf("%s: no warning expected, got %q", n, w)
		}
	}
}
