package apps

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"

	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
)

func TestOverridesParse(t *testing.T) {
	for file, pkg := range Overrides() {
		if !strings.HasSuffix(file, ".nix") || strings.Contains(pkg, " ") {
			t.Errorf("bad line: %s %s", file, pkg)
		}
	}
}

// TestLiveLinks (manual, GENNIX_APPS=1): known links on the real catalogue,
// plus a random sample to read.
func TestLiveLinks(t *testing.T) {
	if os.Getenv("GENNIX_APPS") == "" {
		t.Skip("set GENNIX_APPS=1 (uses the cached catalogues)")
	}
	ox, err := optindex.Load(pkgindex.DefaultChannel())
	if err != nil {
		t.Fatal(err)
	}
	ix, err := pkgindex.Load(pkgindex.DefaultChannel())
	if err != nil {
		t.Fatal(err)
	}
	x := Build(ox, ix)
	for _, tc := range []struct{ pkg, file string }{
		{"openssh", "programs/ssh.nix"},
		{"openssh", "services/networking/ssh/sshd.nix"},
		{"syncthing", "services/networking/syncthing.nix"},
		{"steam", "programs/steam.nix"},
		{"nginx", "services/web-servers/nginx/default.nix"},
		{"postgresql_17", "services/databases/postgresql.nix"},
	} {
		a, ok := x.Of(tc.pkg)
		found := false
		for _, m := range a.Modules {
			found = found || m.File == tc.file
		}
		if !ok || !found {
			t.Errorf("%s should have %s", tc.pkg, tc.file)
		}
	}
	if a, ok := x.OfOption("users.users.<name>.openssh.authorizedKeys.keys"); !ok || a.Family != "openssh" {
		t.Errorf("a user's SSH keys belong to OpenSSH")
	}
	files, opts, via := 0, 0, map[string]int{}
	for _, a := range x.Apps {
		for _, m := range a.Modules {
			files++
			opts += len(m.Options)
			via[m.Via]++
		}
	}
	t.Logf("%d apps, %d modules, %d options linked; by %v", len(x.Apps), files, opts, via)
	r := rand.New(rand.NewSource(7))
	var sample []string
	for _, i := range r.Perm(len(x.Apps))[:40] {
		a := x.Apps[i]
		var ms []string
		for _, m := range a.Modules {
			ms = append(ms, fmt.Sprintf("%s [%s]", m.File, m.Via))
		}
		sample = append(sample, fmt.Sprintf("%-28s %s", a.Package, strings.Join(ms, ", ")))
	}
	t.Log("sample:\n" + strings.Join(sample, "\n"))
}

func TestLiveReview(t *testing.T) {
	if os.Getenv("GENNIX_APPS") == "" {
		t.Skip()
	}
	ox, _ := optindex.Load(pkgindex.DefaultChannel())
	ix, _ := pkgindex.Load(pkgindex.DefaultChannel())
	x := Build(ox, ix)
	var byName, many []string
	for _, a := range x.Apps {
		desc := ""
		if p, ok := ix.Lookup(a.Package); ok {
			desc = p.Desc
			if len(desc) > 50 {
				desc = desc[:50]
			}
		}
		for _, m := range a.Modules {
			if m.Via == "file name" {
				byName = append(byName, fmt.Sprintf("%-40s %-22s %s", m.File, a.Package, desc))
			}
		}
		if len(a.Modules) >= 3 {
			var fs []string
			for _, m := range a.Modules {
				fs = append(fs, m.File)
			}
			many = append(many, a.Family+": "+strings.Join(fs, " "))
		}
	}
	r := rand.New(rand.NewSource(3))
	var s []string
	for _, i := range r.Perm(len(byName))[:60] {
		s = append(s, byName[i])
	}
	t.Log("file-name links:\n" + strings.Join(s, "\n"))
	t.Log("apps with 3+ modules:\n" + strings.Join(many, "\n"))
}

// TestLiveStaleOverrides: every override names a module this NixOS version
// still has (run after a channel update: modules get moved or removed).
func TestLiveStaleOverrides(t *testing.T) {
	if os.Getenv("GENNIX_APPS") == "" {
		t.Skip()
	}
	ox, _ := optindex.Load(pkgindex.DefaultChannel())
	ix, _ := pkgindex.Load(pkgindex.DefaultChannel())
	files := map[string]bool{}
	for _, o := range ox.Opts {
		files[o.Decl] = true
	}
	for file, pkg := range Overrides() {
		if !files[file] {
			t.Errorf("overrides.txt: %s no longer exists in %s", file, ox.Channel)
		}
		if _, ok := ix.Lookup(pkg); pkg != "" && !ok {
			t.Errorf("overrides.txt: package %s no longer exists in %s", pkg, ix.Channel)
		}
	}
}

// TestLiveDesktop: every program on the desktop list exists and has its
// NixOS module.
func TestLiveDesktop(t *testing.T) {
	if os.Getenv("GENNIX_APPS") == "" {
		t.Skip()
	}
	ox, _ := optindex.Load(pkgindex.DefaultChannel())
	ix, _ := pkgindex.Load(pkgindex.DefaultChannel())
	x := Build(ox, ix)
	for file, list := range map[string]func() ([]string, map[string]string){"desktop.txt": Desktop, "homeserver.txt": HomeServer} {
		order, _ := list()
		for _, p := range order {
			if _, ok := ix.Lookup(p); !ok {
				t.Errorf("%s: %s is not a package in %s", file, p, ix.Channel)
			}
			if _, ok := x.Of(p); !ok {
				t.Errorf("%s: %s has no NixOS module", file, p)
			}
		}
	}
}
