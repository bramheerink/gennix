package drift

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChannelUpdate(t *testing.T) {
	newest := strings.Repeat("b", 40)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/nixos-26.11/git-revision" || r.URL.Path == "/nixos-unstable/git-revision" {
			w.Write([]byte(newest + "\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	ChannelBase = srv.URL
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ch := func(ver, suffix, rev string) string {
		d := t.TempDir()
		os.WriteFile(filepath.Join(d, ".version"), []byte(ver), 0o644)
		os.WriteFile(filepath.Join(d, ".version-suffix"), []byte(suffix), 0o644)
		os.WriteFile(filepath.Join(d, ".git-revision"), []byte(rev), 0o644)
		return d
	}
	u, err := ChannelUpdate(context.Background(), ch("26.11", ".937.aaaa", strings.Repeat("a", 40)))
	if err != nil || !u.Available || u.Channel != "nixos-26.11" {
		t.Fatalf("an older release: %+v %v", u, err)
	}
	u, err = ChannelUpdate(context.Background(), ch("26.11", ".940.bbbb", newest))
	if err != nil || u.Available {
		t.Fatalf("the newest release: %+v %v", u, err)
	}
	u, err = ChannelUpdate(context.Background(), ch("27.05", "pre900.cccc", strings.Repeat("c", 40)))
	if err != nil || u.Channel != "nixos-unstable" || !u.Available {
		t.Fatalf("unstable: %+v %v", u, err)
	}
	// flake: the nixpkgs input on a release branch
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "flake.lock"), []byte(`{"root":"root","nodes":{"root":{"inputs":{"nixpkgs":"nixpkgs"}},
	  "nixpkgs":{"locked":{"rev":"`+newest+`"},"original":{"owner":"NixOS","repo":"nixpkgs","ref":"nixos-26.11","type":"github"}}},"version":7}`), 0o644)
	if u, err := FlakeUpdate(context.Background(), d); err != nil || u.Available {
		t.Fatalf("flake on the newest release: %+v %v", u, err)
	}
}
