package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gennix/internal/release"
	"gennix/internal/workspace"
)

func TestParseNotes(t *testing.T) {
	md := "# Release\n\n## Highlights\n\n- [](#opt-services.foo.enable) is great\n\n" +
		"## Backward Incompatibilities {#sec-release-27.05-incompatibilities}\n\n<!-- To avoid merge conflicts -->\n\n" +
		"- The [](#opt-services.avahi.wideArea) option now defaults to `false`.\n\n" +
		"- `fulcrum` has been updated to 2.x. It refuses\n  to start without a flag.\n\n" +
		"- []{#sec-x} `boot.loader.grub.extraConfig` was [changed](https://example.org).\n\n" +
		"## Other Notable Changes\n\n- [](#opt-services.bar.enable) changed\n"
	notes := ParseNotes(md)
	if len(notes) != 3 {
		t.Fatalf("%d notes: %+v", len(notes), notes)
	}
	if strings.Join(notes[0].Modules, ",") != "services.avahi" || notes[0].Text != "The services.avahi.wideArea option now defaults to `false`." {
		t.Errorf("%+v", notes[0])
	}
	if strings.Join(notes[1].Packages, ",") != "fulcrum" || !strings.Contains(notes[1].Text, "It refuses to start") {
		t.Errorf("%+v", notes[1])
	}
	if strings.Join(notes[2].Modules, ",") != "boot.loader.grub" || strings.Contains(notes[2].Text, "{#") || !strings.Contains(notes[2].Text, "was changed.") {
		t.Errorf("%+v", notes[2])
	}
}

func TestRetarget(t *testing.T) {
	for in, want := range map[string]string{
		"github:NixOS/nixpkgs/nixos-26.11":                "github:NixOS/nixpkgs/nixos-27.05",
		"github:NixOS/nixpkgs/nixos-26.11-small":          "github:NixOS/nixpkgs/nixos-27.05-small",
		"github:nix-community/home-manager/release-26.11": "github:nix-community/home-manager/release-27.05",
		"github:NixOS/nixpkgs/nixos-unstable":             "github:NixOS/nixpkgs/nixos-unstable",
		"github:NixOS/nixos-hardware":                     "github:NixOS/nixos-hardware",
		"https://example.org/nixos-26.115.tar.gz":         "https://example.org/nixos-26.115.tar.gz",
	} {
		if got := retarget(in, "26.11", "27.05"); got != want {
			t.Errorf("%s → %s, want %s", in, got, want)
		}
	}
}

func TestFlakeNixpkgs(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "flake.lock"), []byte(`{"root":"root","version":7,"nodes":{
	  "root":{"inputs":{"nixpkgs":"nixpkgs_2"}},
	  "nixpkgs_2":{"locked":{"rev":"c8885d2a398fabc"},"original":{"owner":"NixOS","repo":"nixpkgs","ref":"nixos-26.11","type":"github"}}}}`), 0o644)
	ref, rev, err := flakeNixpkgs(dir)
	if err != nil || ref != "nixos-26.11" || rev != "c8885d2a398fabc" {
		t.Fatal(ref, rev, err)
	}
	os.WriteFile(filepath.Join(dir, "flake.lock"), []byte(`{"root":"root","nodes":{"root":{"inputs":{"nixpkgs":"n"}},
	  "n":{"locked":{"rev":"abc"},"original":{"repo":"nixpkgs","ref":"master"}}}}`), 0o644)
	if _, _, err := flakeNixpkgs(dir); err == nil {
		t.Fatal("a nixpkgs that follows no release branch cannot be upgraded")
	}
}

// overlay makes dst a copy of src: the top-level entries in copy are real
// copies (Nix resolves relative imports from a symlink's target, so code that
// is changed must not be reached through one), the rest are symlinks. files
// (relative paths) then get the given content.
func overlay(t *testing.T, src, dst string, copy []string, files map[string]string) {
	t.Helper()
	os.MkdirAll(dst, 0o755)
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		n := e.Name()
		if slices.Contains(copy, n) {
			if out, err := exec.Command("cp", "-r", filepath.Join(src, n), filepath.Join(dst, n)).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			exec.Command("chmod", "-R", "u+w", filepath.Join(dst, n)).Run()
			continue
		}
		os.Symlink(filepath.Join(src, n), filepath.Join(dst, n))
	}
	for rel, content := range files {
		p := filepath.Join(dst, rel)
		os.Remove(p)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPrepareUpgrade runs a release upgrade against a made-up NixOS 27.05:
// the real NixOS code with another version number, an option that was
// renamed, and a release note about a service the configuration runs.
func TestPrepareUpgrade(t *testing.T) {
	if testing.Short() {
		t.Skip("evaluates NixOS three times")
	}
	if _, err := exec.LookPath("nix-instantiate"); err != nil {
		t.Skip("needs nix-instantiate")
	}
	cur, err := filepath.EvalSymlinks("/nix/var/nix/profiles/per-user/root/channels/nixos")
	if err != nil || release.Version(release.Local(cur)) == "" {
		t.Skip("needs a NixOS release channel")
	}
	ver := release.Version(release.Local(cur))
	next := release.Next(ver)
	tmp := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))

	// the made-up next release
	fake := filepath.Join(tmp, "nixpkgs-next")
	notes := "# Release " + next + "\n\n## Backward Incompatibilities {#sec-release-x-incompatibilities}\n\n" +
		"- [](#opt-services.avahi.wideArea) now defaults to `true`, so check your network.\n\n" +
		"- [](#opt-services.crabfit.enable) is gone.\n\n## Other Notable Changes\n"
	overlay(t, cur, fake, []string{"nixos", "lib"}, map[string]string{
		".version":     next,
		"lib/.version": next,
		"nixos/modules/rename.nix": "{ lib, ... }: { imports = [ " + filepath.Join(cur, "nixos/modules/rename.nix") +
			` (lib.mkRenamedOptionModule [ "zramSwap" "on" ] [ "zramSwap" "enable" ]) ]; }` + "\n",
		"nixos/doc/manual/release-notes/rl-" + strings.ReplaceAll(next, ".", "") + ".section.md": notes,
	})
	rel := "nixos-" + next + ".1.abcdef1234567"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/nixos-"+next {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Location", "https://releases.invalid/nixos/"+next+"/"+rel)
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	defer func(b string) { release.ChannelBase = b }(release.ChannelBase)
	release.ChannelBase = srv.URL
	defer func(f func(context.Context, string, string) (string, error)) { fetchRelease = f }(fetchRelease)
	fetchRelease = func(_ context.Context, url, name string) (string, error) {
		if name != rel || !strings.HasSuffix(url, "/"+rel) {
			t.Errorf("fetch %s %s", url, name)
		}
		return fake, nil
	}

	// a configuration that uses the old name and runs avahi
	dir := filepath.Join(tmp, "nixos", "laptop")
	if err := workspace.EnsureRepo(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "configuration.nix")
	orig := `{ ... }:
{
  boot.loader.grub.enable = false;
  fileSystems."/".device = "/dev/sda1";
  fileSystems."/".fsType = "ext4";
  services.avahi.enable = true;
  # the module was renamed in the next release
  zramSwap.on = true;
  system.stateVersion = "` + ver + `";
}
`
	os.MkdirAll(dir, 0o755)
	os.WriteFile(cfg, []byte(orig), 0o644)
	if err := workspace.Commit(dir, "first"); err != nil {
		t.Fatal(err)
	}
	a := &App{SystemConfig: cfg, ConfigName: "laptop", Channel: "nixos-" + ver, Nixpkgs: cur}

	u, err := a.PrepareUpgrade(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(u)
	if u.FromVer != ver || u.ToVer != next || u.To != rel || u.ChannelURL != ChannelURLBase+"/nixos-"+next {
		t.Errorf("from %s to %s (%s, %s)", u.FromVer, u.ToVer, u.To, u.ChannelURL)
	}
	if !u.OK || len(u.Problems) > 0 {
		t.Errorf("not ok: %v\n%s", u.Problems, u.Report)
	}
	if !strings.Contains(u.Report, "nixos-system-nixos-"+next) && !strings.Contains(u.Report, next) {
		t.Errorf("the check did not use the new code:\n%s", u.Report)
	}
	b, _ := os.ReadFile(cfg)
	if !strings.Contains(string(b), "  zramSwap.enable = true;") || strings.Contains(string(b), "zramSwap.on") {
		t.Errorf("not renamed:\n%s", b)
	}
	if len(u.Renamed) != 1 || !strings.Contains(u.Renamed[0], "zramSwap.on → zramSwap.enable") {
		t.Errorf("renamed: %v", u.Renamed)
	}
	if len(u.Notes) != 1 || !strings.Contains(u.Notes[0], "services.avahi is on") || !strings.Contains(u.Notes[0], "wideArea") {
		t.Errorf("notes: %v", u.Notes)
	}
	if !strings.Contains(string(b), `system.stateVersion = "`+ver+`"`) {
		t.Error("stateVersion must stay")
	}
	u.Undo()
	if b, _ := os.ReadFile(cfg); string(b) != orig {
		t.Errorf("undo:\n%s", b)
	}
	if err := workspace.Clean(dir); err != nil {
		t.Error(err)
	}

	// an update finds nothing newer than what the channel has
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://releases.invalid/nixos/"+ver+"/"+release.Local(cur))
		w.WriteHeader(http.StatusFound)
	})
	if _, err := a.PrepareUpgrade(context.Background(), false); err == nil || !strings.Contains(err.Error(), "is up to date") {
		t.Errorf("update: %v", err)
	}
}

func TestRepinHomeManager(t *testing.T) {
	src := []byte(`{ ... }:
{
  imports = [
    "${builtins.fetchTarball { url = "https://github.com/nix-community/home-manager/archive/release-26.11.tar.gz"; sha256 = "0aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"; }}/nixos"
  ];
}
`)
	m := hmTarball.FindSubmatchIndex(src)
	if m == nil {
		t.Fatal("the download gennix home init writes is not found")
	}
	got := string(repinHM(src, m, "release-27.05", "1bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"))
	want := strings.Replace(strings.Replace(string(src), "release-26.11", "release-27.05", 1), "0aaaa", "1bbbb", 1)
	want = strings.Replace(want, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", 1)
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
