package drift

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	u, err := ChannelUpdate(context.Background(), ch("26.11", ".937.aaaa", strings.Repeat("a", 40)), false)
	if err != nil || !u.Available || u.Channel != "nixos-26.11" {
		t.Fatalf("an older release: %+v %v", u, err)
	}
	u, err = ChannelUpdate(context.Background(), ch("26.11", ".940.bbbb", newest), false)
	if err != nil || u.Available {
		t.Fatalf("the newest release: %+v %v", u, err)
	}
	u, err = ChannelUpdate(context.Background(), ch("27.05", "pre900.cccc", strings.Repeat("c", 40)), false)
	if err != nil || u.Channel != "nixos-unstable" || !u.Available {
		t.Fatalf("unstable: %+v %v", u, err)
	}
	// flake: the nixpkgs input on a release branch
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "flake.lock"), []byte(`{"root":"root","nodes":{"root":{"inputs":{"nixpkgs":"nixpkgs"}},
	  "nixpkgs":{"locked":{"rev":"`+newest+`"},"original":{"owner":"NixOS","repo":"nixpkgs","ref":"nixos-26.11","type":"github"}}},"version":7}`), 0o644)
	if u, err := FlakeUpdate(context.Background(), d, false); err != nil || u.Available {
		t.Fatalf("flake on the newest release: %+v %v", u, err)
	}
}

// TestStaleAnswer: after an update the remembered "newest" is older than
// what runs; that must not be reported as an update (lamport, 2026-12-08).
func TestStaleAnswer(t *testing.T) {
	old, newest := strings.Repeat("a", 40), strings.Repeat("b", 40)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/nixos-26.11/git-revision" {
			w.Write([]byte(newest + "\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	defer func(b string) { ChannelBase = b }(ChannelBase)
	ChannelBase = srv.URL
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	saveCache(map[string]entry{"release:nixos-26.11": {Path: old, At: time.Now()}})
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, ".version"), []byte("26.11"), 0o644)
	os.WriteFile(filepath.Join(d, ".git-revision"), []byte(newest), 0o644)
	u, err := ChannelUpdate(context.Background(), d, false)
	if err != nil || u.Available || u.Latest != newest {
		t.Fatalf("stale answer reported: %+v %v", u, err)
	}
	if loadCache()["release:nixos-26.11"].Path != newest {
		t.Error("the fresh answer is remembered")
	}
}

// TestFreshAsksAgain: a release that came out after the last check is only
// seen once the remembered answer expires, unless the check is fresh
// (gennix status --fresh).
func TestFreshAsksAgain(t *testing.T) {
	have, newer := strings.Repeat("a", 40), strings.Repeat("b", 40)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/nixos-26.11/git-revision" {
			w.Write([]byte(newer + "\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	defer func(b string) { ChannelBase = b }(ChannelBase)
	ChannelBase = srv.URL
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	saveCache(map[string]entry{"release:nixos-26.11": {Path: have, At: time.Now()}})
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, ".version"), []byte("26.11"), 0o644)
	os.WriteFile(filepath.Join(d, ".git-revision"), []byte(have), 0o644)
	if u, err := ChannelUpdate(context.Background(), d, false); err != nil || u.Available {
		t.Fatalf("within the remembered time the old answer stands: %+v %v", u, err)
	}
	if u, err := ChannelUpdate(context.Background(), d, true); err != nil || !u.Available || u.Latest != newer {
		t.Fatalf("a fresh check must see the new release: %+v %v", u, err)
	}
}
