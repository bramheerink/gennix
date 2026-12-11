package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"gennix/internal/app"
	"gennix/internal/configs"
	"gennix/internal/deploy"
	"gennix/internal/drift"
	"gennix/internal/flow"
	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
	"gennix/internal/settings"
	"gennix/internal/workspace"
	"gennix/texts"
	"gennix/themes"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func testIndexes() (*optindex.Index, *pkgindex.Index) {
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "networking.hostName", Type: "string", Default: `"nixos"`, Desc: "The name of the machine."},
		{Name: "services.openssh.enable", Type: "boolean", Default: "false", Desc: "Whether to enable the OpenSSH secure shell daemon.", Decl: "services/networking/ssh/sshd.nix"},
		{Name: "services.openssh.ports", Type: "list of 16 bit unsigned integer", Default: "[ 22 ]", Desc: "Ports to listen on.", Decl: "services/networking/ssh/sshd.nix"},
	})
	ix := pkgindex.FromPkgs("test", []pkgindex.Pkg{{Attr: "git", Version: "2.50", Desc: "Distributed version control system"}, {Attr: "htop", Version: "3.5", Desc: "Interactive process viewer"}})
	return ox, ix
}

// TestNavigate drives the TUI through its main screens without panicking.
// It needs no network: it uses small in-memory catalogues.
func TestNavigate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ pkgs, ... }: {\n  networking.hostName = \"box\";\n  environment.systemPackages = with pkgs; [ git ];\n}\n"), 0o644)
	store := configs.Open()
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, err := New(a, store)
	if err != nil {
		t.Fatal(err)
	}
	ox, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 130, Height: 34})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	for _, k := range []string{"down", "down", "enter", "enter", "down", " ", "esc", "esc", "p", "esc", "C", "esc"} {
		m, _ = m.Update(key(k))
		if v := m.View(); !strings.Contains(v, "gennix") {
			t.Fatalf("after %q the header is missing:\n%s", k, v)
		}
	}
}

// TestSnapshots writes ANSI screenshots of the main screens when
// GENNIX_SNAPSHOT is set to an output directory. It uses the real cached
// catalogues and the configuration in GENNIX_HOME.
func TestSnapshots(t *testing.T) {
	out := os.Getenv("GENNIX_SNAPSHOT")
	if out == "" {
		t.Skip("set GENNIX_SNAPSHOT=<dir> to write screenshots")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	store := configs.Open()
	c, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, err := a.Options(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 36})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	shot := func(name string, keys ...string) {
		for _, k := range keys {
			m, _ = m.Update(key(k))
		}
		os.WriteFile(filepath.Join(out, name+".ansi"), []byte(m.View()), 0o644)
	}
	shot("1-categories", "down", "down", "down")
	shot("2-groups", "enter", "down", "down", "down", "down", "down", "down", "down", "down", "down")
	shot("3-options", "enter", "down", "down", "down", "down", "down", "down", "down")
	shot("4-pending", append([]string{"esc", "esc", "/"}, append(strings.Split("services.openssh.enable", ""), "enter")...)...)
	shot("5-software", "esc", "p", "r", "i", "p", "g", "r", "e", "p")
	shot("6-configs", "esc", "C")
}

// TestSnapshotWins renders the option detail with who-wins data for the
// configuration named in GENNIX_SNAPSHOT_CONFIG (needs GENNIX_SNAPSHOT too).
func TestSnapshotWins(t *testing.T) {
	out, name := os.Getenv("GENNIX_SNAPSHOT"), os.Getenv("GENNIX_SNAPSHOT_CONFIG")
	if out == "" || name == "" {
		t.Skip("set GENNIX_SNAPSHOT and GENNIX_SNAPSHOT_CONFIG")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	store := configs.Open()
	c, err := store.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, _ := a.Options(context.Background())
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 36})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	m, _ = m.Update(key("a"))                              // advanced on
	m, _ = m.Update(key("down"))                           // Your Modules
	for _, k := range []string{"enter", "enter", "down"} { // group, options
		m, _ = m.Update(key(k))
	}
	wins, err := a.WhoWins(context.Background(), []string{"my.gaming.resolution"})
	if err != nil {
		t.Fatal(err)
	}
	m, _ = m.Update(winsMsg{gen: m.(Model).winsGen, wins: wins})
	m, _ = m.Update(key("k"))
	os.WriteFile(filepath.Join(out, "7-yours.ansi"), []byte(m.View()), 0o644)
}

// TestSnapshotHome renders the Home layer of GENNIX_SNAPSHOT_CONFIG.
func TestSnapshotHome(t *testing.T) {
	out, name := os.Getenv("GENNIX_SNAPSHOT"), os.Getenv("GENNIX_SNAPSHOT_CONFIG")
	if out == "" || name == "" {
		t.Skip("set GENNIX_SNAPSHOT and GENNIX_SNAPSHOT_CONFIG")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	store := configs.Open()
	c, err := store.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel(), Home: true}
	ox, err := a.HomeOptions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	m, _ = m.Update(key("down"))
	os.WriteFile(filepath.Join(out, "8-home.ansi"), []byte(m.View()), 0o644)
}

// drive feeds keys and runs the commands they return (like the real program).
func drive(t *testing.T, m tea.Model, keys ...string) tea.Model {
	var run func(cmd tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				run(c)
			}
		case spinMsg, nil:
		default:
			var next tea.Cmd
			m, next = m.Update(msg)
			run(next)
		}
	}
	for _, k := range keys {
		var cmd tea.Cmd
		if len(k) > 1 && k != "enter" && k != "down" && k != "esc" {
			for _, r := range k { // type text
				m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			}
			continue
		}
		m, cmd = m.Update(key(k))
		run(cmd)
	}
	return m
}

// TestSnapshotInspectAdopt walks inspect → adopt through the TUI. It needs
// GENNIX_SNAPSHOT, GENNIX_SNAPSHOT_CONFIG and GENNIX_INSPECT_SRC.
func TestSnapshotInspectAdopt(t *testing.T) {
	out, name, src := os.Getenv("GENNIX_SNAPSHOT"), os.Getenv("GENNIX_SNAPSHOT_CONFIG"), os.Getenv("GENNIX_INSPECT_SRC")
	if out == "" || name == "" || src == "" {
		t.Skip("set GENNIX_SNAPSHOT, GENNIX_SNAPSHOT_CONFIG and GENNIX_INSPECT_SRC")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	store := configs.Open()
	c, err := store.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Root: c.Dir, Channel: pkgindex.DefaultChannel()}
	ox, _ := a.Options(context.Background())
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 130, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	shot := func(n string) { os.WriteFile(filepath.Join(out, n+".ansi"), []byte(m.View()), 0o644) }

	m = drive(t, m, "C")
	for i := 0; i < 12; i++ { // move to the "Look at a configuration" entry
		if mm := m.(Model); mm.cursor < len(mm.entries) && mm.entries[mm.cursor].kind == eInspectNew {
			break
		}
		m = drive(t, m, "down")
	}
	shot("9-start")
	m = drive(t, m, "enter", src, "enter")
	shot("10-report")
	m = drive(t, m, "a", "esc")
	m = drive(t, m, "a")
	shot("11-adopt-prompt")
	if hosts := os.Getenv("GENNIX_INSPECT_HOSTS_SRC"); hosts != "" {
		m = drive(t, m, "esc", "esc", "C")
		for i := 0; i < 12; i++ {
			if mm := m.(Model); mm.cursor < len(mm.entries) && mm.entries[mm.cursor].kind == eInspectNew {
				break
			}
			m = drive(t, m, "down")
		}
		m = drive(t, m, "enter", hosts, "enter")
		shot("12-hosts")
	}
}

// An adopted configuration that nobody reviewed is marked, and T asks first.
func TestUntrusted(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "theirs")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: { networking.hostName = \"box\"; }\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "theirs", Untrusted: "github:someone/cfg"}
	m0, err := New(a, configs.Open())
	if err != nil {
		t.Fatal(err)
	}
	ox, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	if v := m.View(); !strings.Contains(v, "NOT REVIEWED") {
		t.Fatalf("no NOT REVIEWED mark:\n%s", v)
	}
	m, _ = m.Update(key("T"))
	if v := m.View(); !strings.Contains(v, "Are you sure?") || !strings.Contains(v, "github:someone/cfg") {
		t.Fatalf("T does not ask:\n%s", v)
	}
	m, _ = m.Update(key("n"))
	if v := m.View(); !strings.Contains(v, "Cancelled") || a.Untrusted == "" {
		t.Fatalf("anything but yes must keep it unreviewed:\n%s", v)
	}
}

// TestSnapshotMine writes screenshots of My machine with chapters opened,
// a suggestion turned on and a chapter search (GENNIX_SNAPSHOT, real config).
func TestSnapshotMine(t *testing.T) {
	out := os.Getenv("GENNIX_SNAPSHOT")
	if out == "" {
		t.Skip("set GENNIX_SNAPSHOT=<dir> to write screenshots")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	store := configs.Open()
	c, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, err := a.Options(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	shot := func(name string, keys ...string) {
		for _, k := range keys {
			m, _ = m.Update(key(k))
		}
		os.WriteFile(filepath.Join(out, name+".ansi"), []byte(m.View()), 0o644)
	}
	// Desktop & Graphics is the 6th row (after Software and 4 chapters)
	shot("m1-desktop-open", "down", "down", "down", "down", "down", "down", "enter", "down") // Desktop & Graphics: after Software, Program settings and 4 chapters
	shot("m2-suggestion", "down", "down", "down", "down", "down")
	shot("m3-turned-on", " ")
	shot("m4-chapter-search", "end", "enter")
	// the language picker, from a fresh model
	m, _ = m.Update(key("esc"))
	mm := m.(Model)
	if o, ok := ox.Lookup("i18n.defaultLocale"); ok {
		mm.startEdit(o)
		m = mm
		shot("m5-language")
	}
	_ = mm
}

// TestMine: My machine shows only what is in the file, by chapter; a chapter
// opens and closes; a common setting can be turned on from there and then
// shows up with your settings as a pending addition.
func TestMine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ pkgs, ... }: {\n  networking.hostName = \"box\";\n  users.users.alice.isNormalUser = true;\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, err := New(a, configs.Open())
	if err != nil {
		t.Fatal(err)
	}
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "networking.hostName", Type: "string", Default: `"nixos"`, Desc: "The name of the machine."},
		{Name: "services.openssh.enable", Type: "boolean", Default: "false", Desc: "Whether to enable the OpenSSH secure shell daemon.", Decl: "services/networking/ssh/sshd.nix"},
		{Name: "users.users.<name>.isNormalUser", Type: "boolean", Default: "false", Desc: "Whether this is a real user."},
	})
	_, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	model := func() Model { return m.(Model) }
	if model().view != vMine {
		t.Fatalf("a configuration opens on My machine, not %v", model().view)
	}
	goTo := func(match func(entry) bool) {
		t.Helper()
		for i, e := range model().entries {
			if match(e) {
				mm := model()
				mm.cursor = i
				m = mm
				return
			}
		}
		t.Fatalf("not in the list:\n%s", model().View())
	}
	sshChap := optindex.CategoryOf(ox.Opts[1])
	userChap := optindex.CategoryOf(ox.Opts[2])

	// closed chapters show only counts
	if v := m.View(); strings.Contains(v, "networking.hostName") {
		t.Fatalf("settings are shown while their chapter is closed:\n%s", v)
	}
	goTo(func(e entry) bool { return e.kind == eChap && e.chap == "Networking" })
	m, _ = m.Update(key("enter"))
	if v := m.View(); !strings.Contains(v, "networking.hostName") || !strings.Contains(v, `"box"`) {
		t.Fatalf("an open chapter shows your setting:\n%s", v)
	}
	// a per-item setting (users.users.alice...) is found through its option
	goTo(func(e entry) bool { return e.kind == eChap && e.chap == userChap })
	m, _ = m.Update(key("enter"))
	goTo(func(e entry) bool { return e.kind == eMine && e.opt.Name == "users.users.alice.isNormalUser" })

	// a common setting that is not in the file is offered in its chapter
	goTo(func(e entry) bool { return e.kind == eChap && e.chap == sshChap })
	m, _ = m.Update(key("enter"))
	goTo(func(e entry) bool { return e.kind == eSuggest && e.opt.Name == "services.openssh.enable" })
	if v := m.View(); !strings.Contains(v, "not in your file") {
		t.Fatalf("a suggestion must say it is not in your file:\n%s", v)
	}
	m, _ = m.Update(key(" "))
	mm := model()
	e, _ := mm.selected()
	if e.kind != eMine || e.opt.Name != "services.openssh.enable" || mm.pendingCount() != 1 {
		t.Fatalf("turning a suggestion on makes it a pending setting of yours, got %v %q (%d pending)", e.kind, e.opt.Name, mm.pendingCount())
	}
	// ← on a setting folds its chapter and stands on it
	m, _ = m.Update(key("left"))
	mm = model()
	if e, _ := mm.selected(); e.kind != eChap || e.chap != sshChap || mm.openChap[sshChap] {
		t.Fatalf("← must fold the chapter, got %v %q", e.kind, e.chap)
	}
}

// TestRenderSpeed: one key press (move + redraw) must stay far below a key
// repeat interval (~30 ms). Needs the real catalogue and configuration
// (GENNIX_SNAPSHOT set, like the screenshot tests).
func TestRenderSpeed(t *testing.T) {
	if os.Getenv("GENNIX_SNAPSHOT") == "" {
		t.Skip("set GENNIX_SNAPSHOT to measure with the real catalogue")
	}
	store := configs.Open()
	c, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, err := a.Options(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	for _, k := range []string{"down", "down", "down", "down", "down", "enter"} { // open a chapter
		m, _ = m.Update(key(k))
	}
	const n = 40
	start := time.Now()
	for i := 0; i < n; i++ {
		m, _ = m.Update(key("down"))
		_ = m.View()
	}
	per := time.Since(start) / n
	t.Logf("%v per key press", per)
	if per > 15*time.Millisecond {
		t.Errorf("a key press takes %v; it must stay under 15ms", per)
	}

	// typing in the search field searches all options at every letter
	m, _ = m.Update(key("/"))
	start = time.Now()
	for _, k := range []string{"o", "p", "e", "n", "s", "s", "h"} {
		m, _ = m.Update(key(k))
		_ = m.View()
	}
	per = time.Since(start) / 7
	t.Logf("%v per typed letter", per)
	if per > 40*time.Millisecond {
		t.Errorf("a typed letter takes %v; it must stay under 40ms", per)
	}
	// and moving through the results
	start = time.Now()
	for i := 0; i < n; i++ {
		m, _ = m.Update(key("down"))
		_ = m.View()
	}
	per = time.Since(start) / n
	t.Logf("%v per key press in the results", per)
	if per > 15*time.Millisecond {
		t.Errorf("moving through results takes %v per key", per)
	}
}

// TestSnapshotStore writes the software store with a group open (real catalogue).
func TestSnapshotStore(t *testing.T) {
	out := os.Getenv("GENNIX_SNAPSHOT")
	if out == "" {
		t.Skip("set GENNIX_SNAPSHOT=<dir> to write screenshots")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	store := configs.Open()
	c, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, _ := a.Options(context.Background())
	start := time.Now()
	ix, err := a.Index(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("package index loaded in %v", time.Since(start))
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	shot := func(name string, keys ...string) {
		for _, k := range keys {
			m, _ = m.Update(key(k))
		}
		os.WriteFile(filepath.Join(out, name+".ansi"), []byte(m.View()), 0o644)
	}
	// p opens the store; Graphics & Photos is the 6th group (after Installed)
	shot("s1-store", "p")
	shot("s2-graphics", "down", "down", "down", "down", "down", "down", "enter", "down")
	shot("s3-search", "i", "m", "a", "g", "e", " ", "e", "d", "i", "t", "o", "r")
}

// TestStoreSpace: typing a search with a space must not install anything.
func TestStoreSpace(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ pkgs, ... }: {\n  environment.systemPackages = with pkgs; [ git ];\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	for _, k := range []string{"p", "/", "h", "t", "o", "p", " ", "v"} {
		m, _ = m.Update(key(k))
	}
	mm := m.(Model)
	if n := mm.pendingCount(); n != 0 {
		t.Fatalf("typing a search installed %d package(s)", n)
	}
	if got := mm.search.Value(); got != "htop v" {
		t.Fatalf("the space did not reach the search: %q", got)
	}
}

// TestSnapshotBrowse writes the full overview (B) of Network Services.
func TestSnapshotBrowse(t *testing.T) {
	out := os.Getenv("GENNIX_SNAPSHOT")
	if out == "" {
		t.Skip("set GENNIX_SNAPSHOT=<dir> to write screenshots")
	}
	store := configs.Open()
	c, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, _ := a.Options(context.Background())
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	shot := func(name string, keys ...string) {
		for _, k := range keys {
			m, _ = m.Update(key(k))
		}
		os.WriteFile(filepath.Join(out, name+".ansi"), []byte(m.View()), 0o644)
	}
	shot("b1-network-services", "B", "down", "down", "down", "down", "enter")
	shot("b2-first-group", "enter")
}

// TestPicker: an option with known values opens a list; typing filters,
// enter chooses; a list-valued option toggles entries.
func TestPicker(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: {\n  time.timeZone = \"UTC\";\n  services.xserver.xkb.layout = \"us\";\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "time.timeZone", Type: "null or string without spaces", Default: "null", Desc: "The time zone."},
		{Name: "services.xserver.xkb.layout", Type: "string", Default: `"us"`, Desc: "Keyboard layout."},
	})
	_, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.startEdit(ox.Opts[0])
	m = mm
	for _, k := range []string{"t", "o", "k", "y"} {
		m, _ = m.Update(key(k))
	}
	if v := m.View(); !strings.Contains(v, "Asia/Tokyo") {
		t.Fatalf("filtering for toky does not show Asia/Tokyo:\n%s", v)
	}
	m, _ = m.Update(key("enter"))
	mm = m.(Model)
	if c, ok := mm.optCh["time.timeZone"]; !ok || c.Value != "Asia/Tokyo" || mm.view == vPick {
		t.Fatalf("enter must set Asia/Tokyo and close the picker: %+v, view %v", c, mm.view)
	}
	// a list: us stays, th is added (the layouts come from xkeyboard-config
	// in the Nix store, always there on NixOS)
	if _, _, ok := ox.Opts[1].Choices(); !ok {
		t.Skip("no keyboard layouts in this Nix store (not NixOS?)")
	}
	mm.startEdit(ox.Opts[1])
	m = mm
	for _, k := range []string{"t", "h"} {
		m, _ = m.Update(key(k))
	}
	mm = m.(Model)
	for i, e := range mm.entries {
		if e.kind == eChoice && e.choice.Value == "th" {
			mm.cursor = i
		}
	}
	m = mm
	m, _ = m.Update(key("enter"))
	mm = m.(Model)
	if c := mm.optCh["services.xserver.xkb.layout"]; c.Value != "us,th" {
		t.Fatalf("adding th to us must give us,th: %+v", c)
	}
}

// TestPickerList: a list of suggestions (groups) toggles entries, and a value
// of your own can be added.
func TestPickerList(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: {\n  users.users.alice.extraGroups = [ \"networkmanager\" ];\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	o := optindex.Option{Name: "users.users.alice.extraGroups", Type: "list of string", Default: "[ ]", Desc: "Groups."}
	ox := optindex.FromOptions("test", []optindex.Option{{Name: "users.users.<name>.extraGroups", Type: "list of string", Default: "[ ]", Desc: "Groups."}})
	_, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.startEdit(o)
	if mm.view != vPick || mm.pickMode != pickArray {
		t.Fatalf("extraGroups must open a list picker, view %v mode %v", mm.view, mm.pickMode)
	}
	choose := func(value string) {
		t.Helper()
		for i, e := range mm.entries {
			if e.kind == eChoice && valueText(e.choice.Value) == value {
				mm.cursor = i
				var m2 tea.Model = mm
				m2, _ = m2.Update(key("enter"))
				mm = m2.(Model)
				return
			}
		}
		t.Fatalf("%s is not offered:\n%s", value, mm.View())
	}
	choose("audio")
	if got := mm.optCh[o.Name].Value; fmt.Sprint(got) != "[networkmanager audio]" {
		t.Fatalf("adding audio: %v", got)
	}
	// a group of your own
	var m3 tea.Model = mm
	for _, k := range []string{"m", "y", "g", "r", "p"} {
		m3, _ = m3.Update(key(k))
	}
	mm = m3.(Model)
	choose("mygrp")
	if got := mm.optCh[o.Name].Value; fmt.Sprint(got) != "[networkmanager audio mygrp]" {
		t.Fatalf("adding your own group: %v", got)
	}
}

// TestIcons: every category and store group has an emoji, and each is one
// colour-picture emoji of two columns (no variation selector or joiner, which
// terminals measure differently and which would shift the frames).
func TestIcons(t *testing.T) {
	for name, e := range icons {
		if w := lipgloss.Width(e); w != 2 {
			t.Errorf("%s: %q is %d columns wide", name, e, w)
		}
		if strings.ContainsAny(e, "️‍") || len([]rune(e)) != 1 {
			t.Errorf("%s: %q is not a single emoji code point", name, e)
		}
	}
	for _, c := range curatedGroups {
		if icons[c.name] == "" {
			t.Errorf("store group %q has no icon", c.name)
		}
	}
	for _, g := range pkgindex.Groups {
		if icons[g] == "" {
			t.Errorf("store group %q has no icon", g)
		}
	}
	ox, _ := testIndexes()
	for _, c := range ox.Categories() {
		if icons[c.Name] == "" {
			t.Errorf("category %q has no icon", c.Name)
		}
	}
}

// TestStoreSetupHint: a package that NixOS can also set up (programs.X.enable)
// says so in the Store.
func TestStoreSetupHint(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ pkgs, ... }: {\n  environment.systemPackages = [ ];\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "programs.steam.enable", Type: "boolean", Default: "false", Desc: "Whether to enable Steam.", Decl: "programs/steam.nix"},
		{Name: "programs.steam.package", Type: "package", Default: "pkgs.steam", Desc: "The Steam package.", Decl: "programs/steam.nix"},
		{Name: "programs.steam.remotePlay.openFirewall", Type: "boolean", Default: "false", Desc: "Open ports for Remote Play.", Decl: "programs/steam.nix"}})
	ix := pkgindex.FromPkgs("test", []pkgindex.Pkg{{Attr: "steam", Version: "1.0", Desc: "Digital distribution platform"}})
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.entries = []entry{{kind: ePkg, pkg: ix.Pkgs[0]}}
	mm.cursor = 0
	if got := strings.Join(mm.detailLines(70), "\n"); !strings.Contains(got, "NixOS can also set it up") || !strings.Contains(got, "programs.steam.enable") {
		t.Fatalf("no setup hint:\n%s", got)
	}
}

// TestDriftPill: the header says whether the running system matches; newer
// NixOS code has its own pill, whatever that state is.
func TestDriftPill(t *testing.T) {
	m := Model{a: &app.App{ConfigName: "laptop"}}
	m.drift = &drift.Status{State: drift.Current, Updates: &drift.Update{Available: true}}
	if p := m.updatePill(false); !strings.Contains(p, "NixOS update") || !strings.Contains(p, "U") {
		t.Errorf("a newer revision must show, with its key: %q", p)
	}
	if strings.Contains(m.driftPill(), "up to date") {
		t.Error("the state pill must not say up to date next to an update")
	}
	if title, cmd := m.updateDue(); cmd != "gennix update" || !strings.Contains(title, "how to update") {
		t.Errorf("the steps name the command: %q %q", title, cmd)
	}
	m.drift.Updates = &drift.Update{Next: "27.05"}
	if _, cmd := m.updateDue(); cmd != "gennix upgrade" || !strings.Contains(m.updatePill(false), "27.05 is out") || !m.updateMajor() {
		t.Error("a new release is an upgrade")
	}
	// the state does not hide it (lamport: a new kernel waits for a restart)
	m.drift = &drift.Status{State: drift.Restart, Updates: &drift.Update{Available: true}}
	if !strings.Contains(m.driftPill(), "new kernel") || !strings.Contains(m.updatePill(false), "NixOS update") || !m.canUpdate() {
		t.Errorf("restart + update: %q / %q", m.driftPill(), m.updatePill(false))
	}
	// saved but not running: the pill shows, U waits for A
	m.drift = &drift.Status{State: drift.Behind, Updates: &drift.Update{Available: true}}
	if m.canUpdate() || !strings.Contains(m.updatePill(false), "NixOS update") || strings.Contains(m.updatePill(false), "· U") {
		t.Errorf("behind: U must wait for A: %q", m.updatePill(false))
	}
	m.drift = &drift.Status{State: drift.Current, Updates: &drift.Update{EOL: time.Now().AddDate(0, 0, 10).Format("2006-01-02"), Channel: "nixos-26.11", Next: "27.05"}}
	if p := m.updatePill(false); !strings.Contains(p, "support ends") || !m.canUpdate() || !m.updateMajor() {
		t.Errorf("end of support: %q", p)
	}
	for state, want := range map[string]string{
		drift.Current: "system up to date", drift.Restart: "new kernel at the next restart", drift.Testing: "until restart",
		drift.NextBoot: "next restart", drift.Behind: "not on this machine yet", drift.Built: "not on this machine yet", drift.Unknown: "unknown",
	} {
		m.drift = &drift.Status{State: state}
		if got := m.driftPill(); !strings.Contains(got, want) {
			t.Errorf("%s: %q does not say %q", state, got, want)
		}
		if m.updatePill(false) != "" {
			t.Errorf("%s: no update, no pill", state)
		}
	}
}

// updateModel: a TUI on a configuration, with an update known.
func updateModel(t *testing.T, width int, st string, u *drift.Update) Model {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: { }\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "t480s"}
	m0, _ := New(a, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 30})
	mm := m.(Model)
	mm.busy = "" // loaded
	mm.drift = &drift.Status{State: st, Updates: u}
	return mm
}

// TestUpdateHeaderAndFooter: at 80 columns the header keeps the update pill
// (the lists' details on the right go first) and the footer offers U; with
// no update known, R ("updates?") is offered instead.
func TestUpdateHeaderAndFooter(t *testing.T) {
	m := updateModel(t, 80, drift.Restart, &drift.Update{Available: true})
	h := m.header()
	if w := lipgloss.Width(h); w > 80 {
		t.Errorf("header is %d wide:\n%s", w, h)
	}
	if !strings.Contains(h, "new kernel") || !strings.Contains(h, "update") {
		t.Errorf("header at 80 columns:\n%s", h)
	}
	f := m.footer()
	if !strings.Contains(f, "U") || !strings.Contains(f, "update NixOS") {
		t.Errorf("footer must offer U:\n%s", f)
	}
	t.Logf("80 columns, restart + update:\n%s\n%s", ansi.Strip(h), ansi.Strip(f))
	m = updateModel(t, 80, drift.Current, nil)
	f = m.footer()
	if !strings.Contains(f, "updates?") || strings.Contains(f, "update NixOS") {
		t.Errorf("footer must offer R when no update is known:\n%s", f)
	}
	t.Logf("80 columns, up to date:\n%s\n%s", ansi.Strip(m.header()), ansi.Strip(f))
	// narrow: the update pill is still there, shorter if needed
	m = updateModel(t, 70, drift.Restart, &drift.Update{Next: "27.05"})
	if h := m.header(); lipgloss.Width(h) > 70 || !strings.Contains(h, "27.05") {
		t.Errorf("header at 70 columns (%d):\n%s", lipgloss.Width(h), ansi.Strip(h))
	}
}

// TestUpdateInTUI: U runs the update inside the TUI: its question is a
// yes/no in the panel, then the usual keep question.
func TestUpdateInTUI(t *testing.T) {
	old := runUpgrade
	defer func() { runUpgrade = old }()
	sudoReady = func() bool { return true }
	got := make(chan bool, 2)
	var major bool
	runUpgrade = func(ctx context.Context, a *app.App, store *configs.Store, mj bool, ui flow.UI) error {
		major = mj
		fmt.Fprintln(ui.Out, "NixOS 26.11.1344 → 26.11.1731")
		if !ui.Ask("Save this and build NixOS 26.11.1731?") {
			return fmt.Errorf("not confirmed")
		}
		got <- true
		got <- ui.Confirm(time.Now().Add(120 * time.Second))
		return nil
	}
	m := updateModel(t, 120, drift.Restart, &drift.Update{Available: true})
	var tm tea.Model = m
	tm, _ = tm.Update(key("U"))
	if tm.(Model).dep == nil {
		t.Fatalf("U did not start the update; footer:\n%s", tm.(Model).footer())
	}
	pump := func(until func(*deployState) bool) {
		t.Helper()
		for i := 0; i < 50; i++ {
			d := tm.(Model).dep
			if until(d) {
				return
			}
			select {
			case msg := <-d.ch:
				tm, _ = tm.Update(msg)
			case <-time.After(2 * time.Second):
				t.Fatalf("stuck in phase %s: %v", d.phase, d.lines)
			}
		}
	}
	pump(func(d *deployState) bool { return d.phase == "ask" })
	if v := tm.View(); !strings.Contains(v, "Updating NixOS of t480s") || !strings.Contains(v, "Save this and build") {
		t.Fatalf("ask screen:\n%s", v)
	}
	tm, _ = tm.Update(key("y"))
	<-got
	pump(func(d *deployState) bool { return d.phase == "keep" })
	tm, _ = tm.Update(key("k"))
	if !<-got || major {
		t.Error("kept, as an update (not an upgrade)")
	}
	pump(func(d *deployState) bool { return d.phase == "done" })
	if d := tm.(Model).dep; d.err != nil {
		t.Errorf("done with %v", d.err)
	}
	// no: nothing happens
	m = updateModel(t, 120, drift.Current, &drift.Update{Next: "27.05"})
	tm = m
	tm, _ = tm.Update(key("U"))
	pump(func(d *deployState) bool { return d.phase == "ask" })
	tm, _ = tm.Update(key("n"))
	pump(func(d *deployState) bool { return d.phase == "done" })
	if d := tm.(Model).dep; d.err == nil || !major || !strings.Contains(tm.View(), "Not changed") {
		t.Errorf("no must stop it, as an upgrade: %v", d.err)
	}
}

// TestAppView: enter on a program NixOS can set up opens its app view:
// install, turn its module on, and search all its settings.
func TestAppView(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ pkgs, ... }: {\n  environment.systemPackages = [ ];\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "programs.steam.enable", Type: "boolean", Default: "false", Desc: "Whether to enable Steam.", Decl: "programs/steam.nix"},
		{Name: "programs.steam.package", Type: "package", Default: "pkgs.steam", Desc: "The Steam package.", Decl: "programs/steam.nix"},
		{Name: "programs.steam.remotePlay.openFirewall", Type: "boolean", Default: "false", Desc: "Open ports for Remote Play.", Decl: "programs/steam.nix"}})
	ix := pkgindex.FromPkgs("test", []pkgindex.Pkg{{Attr: "steam", Version: "1.0", Desc: "Digital distribution platform"}})
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.open(vPkgs, nil, nil)
	m = mm
	m, _ = m.Update(key("/"))
	for _, k := range "steam" {
		m, _ = m.Update(key(string(k)))
	}
	m, _ = m.Update(key("enter")) // keep the search, on to the results
	mm = m.(Model)
	p := rowOf(mm, "steam")
	mm.cursor = p
	m = mm
	m, _ = m.Update(key("enter"))
	mm = m.(Model)
	if mm.view != vPkgs || !strings.Contains(m.View(), "▾ steam") {
		t.Fatalf("enter must open its settings under it, in the same list: view %v\n%s", mm.view, m.View())
	}
	var kinds []string
	for _, e := range mm.entries {
		kinds = append(kinds, fmt.Sprint(e.kind, ":", e.opt.Name, e.pkg.Attr))
	}
	all := -1
	for i, e := range mm.entries {
		if e.kind == eAppAll && e.nested {
			all = i
		}
	}
	if len(mm.entries) < p+5 || mm.entries[p].kind != ePkg || mm.entries[p+1].short != "install" || mm.entries[p+2].kind != eHead || mm.entries[p+3].opt.Name != "programs.steam.enable" || all < 0 || !mm.entries[p+2].nested {
		t.Fatalf("app view rows: %v", kinds)
	}
	// install the program from its own row
	mm.cursor = p + 1
	m = mm
	m, _ = m.Update(key("enter"))
	mm = m.(Model)
	if !slices.Contains(mm.addPkgs, "steam") {
		t.Fatalf("enter on the program row installs it: %v", mm.addPkgs)
	}
	// turn it on
	mm.cursor = p + 3
	m = mm
	m, _ = m.Update(key("enter"))
	mm = m.(Model)
	if c := mm.optCh["programs.steam.enable"]; c.Value != true {
		t.Fatalf("enter must turn Steam on: %+v", mm.optCh)
	}
	// all its settings
	mm.cursor = all
	m = mm
	m, _ = m.Update(key("enter"))
	mm = m.(Model)
	if mm.view != vSearch || len(mm.entries) != 3 {
		t.Fatalf("search all settings of the app: view %v, %d rows", mm.view, len(mm.entries))
	}
}

// TestSnapshotApp renders the app view of a few programs (GENNIX_SNAPSHOT).
func TestSnapshotApp(t *testing.T) {
	out := os.Getenv("GENNIX_SNAPSHOT")
	if out == "" {
		t.Skip("set GENNIX_SNAPSHOT=<dir> to write screenshots")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	store := configs.Open()
	c, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, _ := a.Options(context.Background())
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 150, Height: 34})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	for _, name := range []string{"openssh", "steam", "syncthing"} {
		mm := m.(Model)
		p, _ := ix.Lookup(name)
		ap, ok := mm.appOf(name)
		if !ok {
			t.Fatalf("%s has no app", name)
		}
		mm.openApp(p, ap)
		mm.cursor = 1
		os.WriteFile(filepath.Join(out, "app-"+name+".ansi"), []byte(mm.View()), 0o644)
	}
}

// TestServerFold: server chapters you have nothing in wait folded at the
// bottom; one you use stays where it is.
func TestServerFold(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: {\n  services.postgresql.enable = true;\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "services.postgresql.enable", Type: "boolean", Default: "false", Desc: "PostgreSQL.", Decl: "services/databases/postgresql.nix"},
		{Name: "services.nginx.enable", Type: "boolean", Default: "false", Desc: "Nginx.", Decl: "services/web-servers/nginx/default.nix"},
		{Name: "networking.hostName", Type: "string", Default: `"nixos"`, Desc: "Host name."}})
	_, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	var top []string
	for _, e := range mm.entries {
		if e.kind == eChap && e.short == "" {
			top = append(top, e.chap)
		}
	}
	got := strings.Join(top, " | ")
	if !strings.Contains(got, "Databases") || strings.Contains(got, "Web Servers") || !strings.HasSuffix(got, serverFold) {
		t.Fatalf("chapters: %s", got)
	}
	mm.openChap[serverFold] = true
	mm.rebuild()
	found := false
	for _, e := range mm.entries {
		found = found || e.kind == eChap && e.chap == "Web Servers" && e.short != ""
	}
	if !found {
		t.Fatal("Web Servers must be inside Server software")
	}
}

// TestDeployInTUI: A deploys inside the TUI: progress in a panel, the sudo
// password in a hidden field (and not kept), the keep question with a
// countdown, and back to gennix afterwards.
func TestDeployInTUI(t *testing.T) {
	var gotPassword string
	sudoReady = func() bool { return false }
	sudoAccept = func(p string) bool { gotPassword = p; return p == "secret" }
	kept := make(chan bool, 1)
	runDeploy = func(ctx context.Context, a *app.App, store *configs.Store, ui flow.UI) error {
		fmt.Fprintln(ui.Out, "[1/6] Checking the configuration…")
		if err := ui.Sudo(); err != nil {
			return err
		}
		fmt.Fprintln(ui.Out, "[5/6] Trial…")
		kept <- ui.Confirm(time.Now().Add(120 * time.Second))
		return nil
	}
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: { }\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	mm := m.(Model)
	mm.startDeploy()
	m = mm
	// pump the deploy's messages until it waits for us
	pump := func(until func(*deployState) bool) {
		t.Helper()
		for i := 0; i < 50; i++ {
			d := m.(Model).dep
			if until(d) {
				return
			}
			select {
			case msg := <-d.ch:
				m, _ = m.Update(msg)
			case <-time.After(2 * time.Second):
				t.Fatalf("stuck in phase %s: %v", d.phase, d.lines)
			}
		}
	}
	typeText := func(s string) {
		for _, r := range s {
			m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
	}
	pump(func(d *deployState) bool { return d.phase == "password" })
	if v := m.View(); !strings.Contains(v, "sudo password") || !strings.Contains(v, "[1/6]") {
		t.Fatalf("password screen:\n%s", v)
	}
	typeText("wrong")
	if strings.Contains(m.View(), "wrong") {
		t.Fatal("the password must not be shown")
	}
	m, _ = m.Update(key("enter"))
	pump(func(d *deployState) bool { return d.phase == "password" && d.pwWrong })
	typeText("secret")
	m, _ = m.Update(key("enter"))
	if m.(Model).dep.pw.Value() != "" {
		t.Fatal("the password must not stay in the field")
	}
	pump(func(d *deployState) bool { return d.phase == "keep" })
	if gotPassword != "secret" || !strings.Contains(m.View(), "Keep it?") {
		t.Fatalf("keep screen:\n%s", m.View())
	}
	m, _ = m.Update(key("k"))
	if !<-kept {
		t.Fatal("k must keep it")
	}
	pump(func(d *deployState) bool { return d.phase == "done" })
	m, _ = m.Update(key("enter"))
	if m.(Model).dep != nil {
		t.Fatal("enter must return to gennix")
	}
}

// TestAddUser: "＋ add a user" asks a name, checks it, makes it a normal user
// and opens its settings.
func TestAddUser(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: {\n  users.users.alice.isNormalUser = true;\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "users.users.<name>.isNormalUser", Type: "boolean", Default: "false", Desc: "Normal user."},
		{Name: "users.users.<name>.description", Type: "string", Default: `""`, Desc: "Full name."},
		{Name: "users.users.<name>.extraGroups", Type: "list of string", Default: "[ ]", Desc: "Groups."}})
	_, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.openChap["Users & Security"] = true
	mm.rebuild()
	found := false
	for i, e := range mm.entries {
		if e.kind == eAddItem && e.short == "users.users" {
			mm.cursor, found = i, true
		}
	}
	if !found {
		t.Fatalf("no add-a-user row:\n%s", mm.View())
	}
	m = mm
	m, _ = m.Update(key("enter"))
	typeIn := func(s string) {
		for _, r := range s {
			m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
		m, _ = m.Update(key("enter"))
	}
	typeIn("Alice Smith")
	if mm = m.(Model); mm.view == vItem || !strings.Contains(mm.status, "not a valid name") {
		t.Fatalf("a bad name must be refused: %q", mm.status)
	}
	m, _ = m.Update(key("enter")) // the add row again
	typeIn("alice")
	if mm = m.(Model); !strings.Contains(mm.status, "already") {
		t.Fatalf("an existing user must be refused: %q", mm.status)
	}
	m, _ = m.Update(key("enter"))
	typeIn("zzgennixtest")
	mm = m.(Model)
	if mm.view != vItem || mm.optCh["users.users.zzgennixtest.isNormalUser"].Value != true {
		t.Fatalf("new user: view %v, pending %+v, status %q", mm.view, mm.optCh, mm.status)
	}
	var names []string
	for _, e := range mm.entries {
		names = append(names, e.opt.Name)
	}
	if !slices.Contains(names, "users.users.zzgennixtest.extraGroups") || !strings.Contains(mm.status, "zzgennixtest's password") {
		t.Fatalf("settings %v, status %q", names, mm.status)
	}
}

// TestNewUserPassword: after a deploy, a user added in this session gets a
// password (asked twice, hidden), set with chpasswd.
func TestNewUserPassword(t *testing.T) {
	var set string
	setUserPassword = func(name, pw string) error { set = name + ":" + pw; return nil }
	runDeploy = func(ctx context.Context, a *app.App, store *configs.Store, ui flow.UI) error { return nil }
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: { }\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	m0.newUsers = []string{"root"} // an account that exists everywhere
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	mm := m.(Model)
	mm.startDeploy()
	m = mm
	for m.(Model).dep.phase != "userpw" {
		select {
		case msg := <-m.(Model).dep.ch:
			m, _ = m.Update(msg)
		case <-time.After(2 * time.Second):
			t.Fatalf("no password question; phase %s", m.(Model).dep.phase)
		}
	}
	typeIn := func(s string) {
		for _, r := range s {
			m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
		m, _ = m.Update(key("enter"))
	}
	if strings.Contains(m.View(), "s3cret") {
		t.Fatal("the password must not be shown")
	}
	typeIn("s3cret")
	typeIn("other")
	if set != "" {
		t.Fatal("different passwords must not be set")
	}
	typeIn("s3cret")
	for _, r := range "s3cret" {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	var cmd tea.Cmd
	m, cmd = m.Update(key("enter"))
	if m.(Model).dep.phase != "running" || cmd == nil {
		t.Fatal("chpasswd runs off the UI loop")
	}
	m, _ = m.Update(cmd())
	if set != "root:s3cret" || m.(Model).dep.phase != "done" {
		t.Fatalf("set %q, phase %s", set, m.(Model).dep.phase)
	}
}

// TestItemsExplained: every "add a …" row explains in the detail panel what
// the item is.
func TestItemsExplained(t *testing.T) {
	for _, c := range itemSets {
		if _, body := texts.UI(c.text); len(body) < 80 {
			t.Errorf("%s: no texts/en/ui/%s.md for the detail panel", c.prefix, c.text)
		}
		m := Model{entries: []entry{{kind: eAddItem, short: c.prefix}}}
		if lines := m.detailLines(60); len(lines) < 5 {
			t.Errorf("%s: detail panel nearly empty: %q", c.prefix, lines)
		}
	}
}

// TestMarkdown: help texts lose their marks when rendered, and links get a
// number that a key follows.
func TestMarkdown(t *testing.T) {
	lines := markdown("Turn on **this** with `x.enable`.\n\n- one\n- two\n\n> careful", 40)
	all := stripANSI(strings.Join(lines, "\n"))
	for _, raw := range []string{"**", "`", "> "} {
		if strings.Contains(all, raw) {
			t.Errorf("raw Markdown %q left in %q", raw, all)
		}
	}
	for _, want := range []string{"this", "x.enable", "• one", "careful"} {
		if !strings.Contains(all, want) {
			t.Errorf("%q missing in %q", want, all)
		}
	}
	var links []link
	s := withLinks("Use [SSH](option:services.openssh.enable) or [Firefox](pkg:firefox).", &links)
	if len(links) != 2 || links[0].target != "services.openssh.enable" || links[1].kind != "pkg" || !strings.Contains(s, "**SSH**¹") {
		t.Errorf("links: %q %+v", s, links)
	}
	m := Model{}
	if m.linkKey("alt+2") != 2 || m.linkKey("x") != 0 {
		t.Error("alt+number must follow a link")
	}
}

// TestSnapshotHelp writes screenshots of help texts (Markdown, links) in a
// few themes (GENNIX_SNAPSHOT, real config).
func TestSnapshotHelp(t *testing.T) {
	out := os.Getenv("GENNIX_SNAPSHOT")
	if out == "" {
		t.Skip("set GENNIX_SNAPSHOT=<dir> to write screenshots")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	store := configs.Open()
	c, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, err := a.Options(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ix, _ := a.Index(context.Background())
	for _, th := range []string{"nixos", "gruvbox", "high-contrast"} {
		tt, err := themes.Load(th)
		if err != nil {
			t.Fatal(err)
		}
		applyTheme(tt)
		m0, _ := New(a, store)
		applyTheme(tt)
		var m tea.Model = m0
		m, _ = m.Update(tea.WindowSizeMsg{Width: 150, Height: 42})
		m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
		goTo := func(f func(entry) bool) {
			mm := m.(Model)
			for i, e := range mm.entries {
				if f(e) {
					mm.cursor = i
					m = mm
					return
				}
			}
			t.Fatalf("not found")
		}
		goTo(func(e entry) bool { return e.kind == eChap && e.chap == "Users & Security" })
		m, _ = m.Update(key("enter"))
		goTo(func(e entry) bool { return e.kind == eAddItem && e.short == "users.users" })
		os.WriteFile(filepath.Join(out, "help-adduser-"+th+".ansi"), []byte(m.View()), 0o644)
		goTo(func(e entry) bool {
			return e.kind == eAddItem && e.short == "fileSystems" || e.kind == eChap && e.chap == "System & Boot"
		})
		if mm := m.(Model); mm.entries[mm.cursor].kind == eChap {
			m, _ = m.Update(key("enter"))
			goTo(func(e entry) bool { return e.kind == eAddItem && e.short == "fileSystems" })
		}
		os.WriteFile(filepath.Join(out, "help-drive-"+th+".ansi"), []byte(m.View()), 0o644)
		m, _ = m.Update(key("/"))
		for _, r := range "services.openssh.enable" {
			m, _ = m.Update(key(string(r)))
		}
		os.WriteFile(filepath.Join(out, "help-option-"+th+".ansi"), []byte(m.View()), 0o644)
		if th == "nixos" {
			// a link in a help text leads to its option (on a fresh walk: models share their entries)
			m, _ = m.Update(key("esc"))
			goTo(func(e entry) bool { return e.kind == eAddItem && e.short == "users.users" })
			m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1"), Alt: true})
			mm := m.(Model)
			if e, ok := mm.selected(); mm.view != vSearch || !ok || e.opt.Name != "users.users.<name>.extraGroups" {
				t.Errorf("alt+1 on add a user must open users.users.<name>.extraGroups, got view %v %q", mm.view, e.opt.Name)
			}
		}
	}
	applyTheme(func() themes.Theme { t, _ := themes.Load(themes.Default); return t }())
}

// TestInstalledByModule: a program a module installs (programs.firefox.enable)
// counts as installed, with the reason (GENNIX_SNAPSHOT, real config that
// turns firefox on).
func TestInstalledByModule(t *testing.T) {
	if os.Getenv("GENNIX_SNAPSHOT") == "" {
		t.Skip("set GENNIX_SNAPSHOT=<dir> to use the real configuration")
	}
	store := configs.Open()
	c, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	a := &app.App{SystemConfig: c.Main(), ConfigName: c.Name, Channel: pkgindex.DefaultChannel()}
	ox, err := a.Options(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ix, _ := a.Index(context.Background())
	m0, _ := New(a, store)
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	if v, ok := mm.cur["programs.firefox.enable"]; !ok || strings.TrimSpace(v.Value) != "true" {
		t.Skip("this configuration does not turn on programs.firefox.enable")
	}
	if by := mm.installedBy("firefox"); by != "programs.firefox.enable" || !mm.isInstalled("firefox") {
		t.Errorf("firefox must be installed by programs.firefox.enable, got %q", by)
	}
	if mm.isInstalled("firefox-bin") {
		t.Error("firefox-bin is not what the module installs")
	}
	if !slices.Contains(mm.moduleInstalled(), "firefox") {
		t.Errorf("the store must list firefox as installed: %v", mm.moduleInstalled())
	}
}

// regionModel opens the region screen on a configuration, the way a user
// gets there: editing any locale setting.
func regionModel(t *testing.T, cfg string) Model {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte(cfg), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{{Name: "i18n.defaultLocale", Type: "string", Default: `"en_US.UTF-8"`, Desc: "Locale."},
		{Name: "i18n.extraLocaleSettings", Type: "attribute set of string", Default: "{ }", Desc: "Formats."},
		{Name: "time.timeZone", Type: "null or string", Default: "null", Desc: "Time zone."}})
	_, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.startEdit(optindex.Option{Name: "i18n.extraLocaleSettings.LC_MONETARY", Type: "string"})
	if mm.view != vRegion {
		t.Fatalf("editing a locale setting must open the region screen, view %v", mm.view)
	}
	if e, _ := mm.selected(); e.short != "money" {
		t.Fatalf("the cursor must be on the row of that setting, is on %q", e.short)
	}
	return mm
}

// regionChoose opens a row of the region screen and chooses the first value
// for which ok holds.
func regionChoose(t *testing.T, mm Model, row string, ok func(optindex.Choice) bool) Model {
	t.Helper()
	for i, e := range mm.entries {
		if e.kind == eAspect && e.short == row {
			mm.cursor = i
		}
	}
	var m tea.Model = mm
	m, _ = m.Update(key("enter"))
	mm = m.(Model)
	if mm.view != vPick {
		t.Fatalf("%s: no picker", row)
	}
	for i, e := range mm.entries {
		if e.kind == eChoice && ok(e.choice) {
			mm.cursor = i
			if !strings.Contains(mm.View(), "With this choice") {
				t.Fatalf("%s: the preview of everything a choice changes is missing:\n%s", row, mm.View())
			}
			m, _ = tea.Model(mm).Update(key("enter"))
			if mm = m.(Model); mm.view != vRegion {
				t.Fatalf("%s: choosing must return to the region screen", row)
			}
			return mm
		}
	}
	t.Fatalf("%s: no such choice among %d", row, len(mm.entries))
	return mm
}

func label(s string) func(optindex.Choice) bool {
	return func(c optindex.Choice) bool { return c.Label == s }
}

const thaiFormats = "{ ... }: {\n  i18n.defaultLocale = \"en_US.UTF-8\";\n  i18n.extraLocaleSettings = {\n" +
	"    LC_ADDRESS = \"th_TH.UTF-8\";\n    LC_IDENTIFICATION = \"th_TH.UTF-8\";\n    LC_MEASUREMENT = \"th_TH.UTF-8\";\n" +
	"    LC_MONETARY = \"th_TH.UTF-8\";\n    LC_NAME = \"th_TH.UTF-8\";\n    LC_NUMERIC = \"th_TH.UTF-8\";\n" +
	"    LC_PAPER = \"th_TH.UTF-8\";\n    LC_TELEPHONE = \"th_TH.UTF-8\";\n    LC_TIME = \"th_TH.UTF-8\";\n  };\n}\n"

// TestRegionScreen: outcomes instead of locale names; a choice writes the
// one setting it belongs to and keeps the rest.
func TestRegionScreen(t *testing.T) {
	t.Run("shows what you see", func(t *testing.T) {
		v := regionModel(t, thaiFormats).View()
		for _, want := range []string{"another era", "2569", "baht", "24-hour", "English · en_US.UTF-8"} {
			if !strings.Contains(v, want) {
				t.Fatalf("missing %q:\n%s", want, v)
			}
		}
	})
	t.Run("years as 2026 changes LC_TIME only, and keeps the clock and dates", func(t *testing.T) {
		mm := regionChoose(t, regionModel(t, thaiFormats), "era", label("2026 (the common era)"))
		c, ok := mm.optCh[optFormats+".LC_TIME"]
		if !ok || len(mm.optCh) != 1 {
			t.Fatalf("one change, to LC_TIME: %+v", mm.optCh)
		}
		f, _ := optindex.LocaleFormatOf(c.Value.(string))
		if f.Era || f.Clock != "24" || f.Order != "DMY" {
			t.Fatalf("LC_TIME %s: era %v, clock %s, order %s", f.Locale, f.Era, f.Clock, f.Order)
		}
		if strings.Contains(mm.View(), "another era ·") {
			t.Fatalf("the screen still shows the Buddhist year:\n%s", mm.View())
		}
	})
	t.Run("euro on a plain configuration: one new block, English formatting", func(t *testing.T) {
		mm := regionChoose(t, regionModel(t, "{ ... }: {\n  networking.hostName = \"x\";\n}\n"), "money",
			func(c optindex.Choice) bool { return strings.Contains(c.Label, "euro") })
		all, ok := mm.optCh[optFormats].Value.(map[string]any)
		if !ok || len(all) != 1 || all["LC_MONETARY"] != "en_IE.UTF-8" {
			t.Fatalf("formats: %+v", mm.optCh)
		}
		// a second choice goes into the same new block
		mm = regionChoose(t, mm, "clock", label("24-hour · 14:05:00"))
		all = mm.optCh[optFormats].Value.(map[string]any)
		f, _ := optindex.LocaleFormatOf(all["LC_TIME"].(string))
		if len(all) != 2 || f.Clock != "24" || f.Lang() != "en" {
			t.Fatalf("formats: %+v", all)
		}
	})
	t.Run("choosing what is there changes nothing", func(t *testing.T) {
		mm := regionChoose(t, regionModel(t, thaiFormats), "paper", label("A4"))
		if len(mm.optCh) != 0 {
			t.Fatalf("changes: %+v", mm.optCh)
		}
	})
}

// TestRegionProfiles: the ready-made combinations set the language and all
// regional formats together.
func TestRegionProfiles(t *testing.T) {
	presets := func(t *testing.T, cfg, name string) Model {
		return regionChoose(t, regionModel(t, cfg), "presets", label(name))
	}
	t.Run("marks the current one", func(t *testing.T) {
		mm := regionModel(t, thaiFormats)
		if !mm.regionIs(regionProfiles[6].P) || mm.regionIs(regionProfiles[0].P) {
			t.Fatal("the Thai-formats profile must be marked as current")
		}
	})
	t.Run("same everywhere removes the block", func(t *testing.T) {
		mm := presets(t, thaiFormats, "English (US) everywhere")
		if c := mm.optCh[optFormats]; !c.Unset {
			t.Fatalf("formats must go: %+v", mm.optCh)
		}
		if _, ok := mm.optCh[optLang]; ok {
			t.Fatal("the language did not change")
		}
	})
	t.Run("other formats change the block", func(t *testing.T) {
		mm := presets(t, thaiFormats, "English (US), European formats")
		for _, k := range lcKeys {
			if c := mm.optCh[optFormats+"."+k]; c.Value != "en_IE.UTF-8" {
				t.Fatalf("%s: %+v", k, c)
			}
		}
		if !mm.regionIs(regionProfiles[1].P) {
			t.Fatal("the chosen profile must be marked")
		}
	})
	t.Run("no block yet: one new block", func(t *testing.T) {
		mm := presets(t, "{ ... }: {\n  networking.hostName = \"x\";\n}\n", "English (US), Dutch formats")
		all, ok := mm.optCh[optFormats].Value.(map[string]any)
		if !ok || len(all) != 9 || all["LC_TIME"] != "nl_NL.UTF-8" {
			t.Fatalf("formats: %+v", mm.optCh[optFormats])
		}
	})
}

// TestRegionRow: the Language chapter starts with a row for language and
// formats together, which opens the region screen.
func TestRegionRow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: {\n  networking.hostName = \"x\";\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "time.timeZone", Type: "null or string", Default: "null", Desc: "Time zone."},
		{Name: "i18n.defaultLocale", Type: "string", Default: `"en_US.UTF-8"`, Desc: "Locale."}})
	_, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.openChap[regionChap] = true
	mm.rebuild()
	for i, e := range mm.entries {
		if e.kind == eRegion {
			mm.cursor = i
			if !strings.Contains(mm.View(), "English (US) everywhere") {
				t.Fatalf("the row must say which combination applies:\n%s", mm.View())
			}
			var m2 tea.Model = mm
			m2, _ = m2.Update(key("enter"))
			if p := m2.(Model); p.view != vRegion {
				t.Fatalf("enter must open the region screen")
			}
			return
		}
	}
	t.Fatal("no language-and-formats row in the chapter")
}

// TestReadableConfirm: text typed into a free-text setting needs a second
// enter, which the edit panel asks for; esc cancels it.
func TestReadableConfirm(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: {\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test", ConfirmReadable: true}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "services.foo.motd", Type: "string", Default: `""`, Desc: "Message of the day."},
	})
	_, ix := testIndexes()
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	type_ := func(m tea.Model) tea.Model {
		mm := m.(Model)
		mm.startEdit(ox.Opts[0])
		m = mm
		for _, k := range []string{"h", "i"} {
			m, _ = m.Update(key(k))
		}
		return m
	}
	m = type_(m)
	if v := m.View(); !strings.Contains(v, "readable by every user") {
		t.Fatalf("the edit panel must warn that the text is readable by everyone:\n%s", v)
	}
	m, _ = m.Update(key("enter"))
	if _, ok := m.(Model).optCh["services.foo.motd"]; ok || !m.(Model).editing {
		t.Fatal("the first enter only asks")
	}
	if v := m.View(); !strings.Contains(v, "Are you sure?") {
		t.Fatalf("the question is a popup:\n%s", v)
	}
	m, _ = m.Update(key("n"))
	if _, ok := m.(Model).optCh["services.foo.motd"]; ok || !m.(Model).editing {
		t.Fatal("no: back to typing, nothing written")
	}
	m, _ = m.Update(key("enter"))
	m, _ = m.Update(key("y"))
	c, ok := m.(Model).optCh["services.foo.motd"]
	if !ok || c.Value != "hi" || !c.Confirmed {
		t.Fatalf("yes writes it, confirmed: %+v", c)
	}
}

// TestExpandCollapse: enter on an open program closes it again.
func TestExpandCollapse(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	a := &app.App{}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "programs.steam.enable", Type: "boolean", Default: "false", Desc: "Whether to enable Steam.", Decl: "programs/steam.nix"},
		{Name: "programs.steam.package", Type: "package", Default: "pkgs.steam", Desc: "The Steam package.", Decl: "programs/steam.nix"}})
	ix := pkgindex.FromPkgs("test", []pkgindex.Pkg{{Attr: "steam", Version: "1.0", Desc: "Digital distribution platform"}})
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.open(vPkgs, nil, nil)
	m = mm
	m, _ = m.Update(key("/"))
	for _, k := range "steam" {
		m, _ = m.Update(key(string(k)))
	}
	m, _ = m.Update(key("enter")) // keep the search, on to the results
	n := len(m.(Model).entries)
	mm = m.(Model)
	p := rowOf(mm, "steam")
	mm.cursor = p
	m = mm
	m, _ = m.Update(key("enter"))
	if len(m.(Model).entries) <= n {
		t.Fatal("enter opens the settings")
	}
	// every row under it shows its details (the last one crashed: no program screen)
	for i := range m.(Model).entries {
		mm := m.(Model)
		mm.cursor = i
		if v := mm.View(); i == len(mm.entries)-1 && !strings.Contains(v, "steam") {
			t.Errorf("row %d: no details\n%s", i, v)
		}
	}
	mm = m.(Model)
	mm.cursor = p
	m = mm
	m, _ = m.Update(key("enter"))
	if len(m.(Model).entries) != n || !strings.Contains(m.View(), "▸ steam") {
		t.Fatalf("enter again closes them\n%s", m.View())
	}
}

// TestApplyKeyWhereYouType: in the software list a letter goes into the
// search, so every hint says ctrl+s and ctrl+r, and those keys work.
func TestApplyKeyWhereYouType(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ pkgs, ... }: {\n  environment.systemPackages = [ ];\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ox := optindex.FromOptions("test", nil)
	ix := pkgindex.FromPkgs("test", []pkgindex.Pkg{{Attr: "mosh", Version: "1.4.0", Desc: "Mobile shell"}})
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	mm := m.(Model)
	mm.open(vPkgs, nil, nil)
	mm.addPkgs = []string{"mosh"}
	mm.recount()
	mm.focusSearch()
	m = mm
	v := m.View()
	if !strings.Contains(v, "ctrl+s to save") || strings.Contains(v, "  s to save") {
		t.Errorf("the header must say ctrl+s where you type:\n%s", v)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if len(m.(Model).addPkgs) != 1 || !strings.Contains(m.View(), "Discard all 1 pending changes?") {
		t.Fatal("ctrl+r asks first")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if len(m.(Model).addPkgs) != 0 {
		t.Error("ctrl+r discards the pending changes")
	}
}

// TestOneKeyModel: in the search field letters type; in the list they are
// commands; ? lists what can be done and runs it; tab reaches the buttons of
// the Changes panel. The footer only names keys that work there.
func TestOneKeyModel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ pkgs, ... }: {\n  environment.systemPackages = [ ];\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	ix := pkgindex.FromPkgs("test", []pkgindex.Pkg{{Attr: "mosh", Version: "1.4.0", Desc: "Mobile shell"}, {Attr: "ripgrep", Version: "14", Desc: "Search tool"}})
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = m.Update(loadedMsg{ox: optindex.FromOptions("test", nil), ix: ix})
	mm := m.(Model)
	mm.open(vPkgs, nil, nil)
	mm.addPkgs = []string{"mosh"}
	mm.recount()
	m = mm
	pending := func() int { return len(m.(Model).addPkgs) }
	m, _ = m.Update(key("/")) // into the search field

	// typing: r is a letter of the search
	m, _ = m.Update(key("r"))
	if pending() != 1 || m.(Model).search.Value() != "r" || !strings.Contains(m.View(), "typing") {
		t.Fatalf("in the search field r types: %q, %d pending", m.(Model).search.Value(), pending())
	}
	// to the list: now r discards
	m, _ = m.Update(key("down"))
	if mm := m.(Model); mm.typing() || strings.Contains(m.View(), "ctrl+s to save") {
		t.Fatal("down moves to the list, and the hints say s there")
	}
	m, _ = m.Update(key("r"))
	if pending() != 1 {
		t.Fatal("r asks first")
	}
	if !strings.Contains(m.View(), "Are you sure?") {
		t.Fatalf("the question is a popup:\n%s", m.View())
	}
	m, _ = m.Update(key("x"))
	if pending() != 1 || m.(Model).confirmFn == nil {
		t.Fatal("a stray key does nothing: the question stays")
	}
	m, _ = m.Update(key("n"))
	if pending() != 1 || !strings.Contains(m.View(), "Cancelled") {
		t.Fatal("n cancels")
	}
	m, _ = m.Update(key("r"))
	m, _ = m.Update(key("enter"))
	if pending() != 0 {
		t.Fatal("in the list r, then enter, discards")
	}

	// the actions menu runs what you choose, on the screen you came from
	mm = m.(Model)
	mm.addPkgs = []string{"mosh"}
	mm.recount()
	m = mm
	m, _ = m.Update(key("?"))
	if m.(Model).view != vActions || !strings.Contains(m.View(), "Discard the pending changes") {
		t.Fatalf("? lists the actions: view %v typing %v\n%s", m.(Model).view, m.(Model).listFocus, m.View())
	}
	for _, k := range "discard" {
		m, _ = m.Update(key(string(k)))
	}
	m, _ = m.Update(key("enter"))
	m, _ = m.Update(key("enter")) // yes
	if m.(Model).view != vPkgs || pending() != 0 {
		t.Fatalf("choosing discard runs it back in the software list: view %v, %d pending", m.(Model).view, pending())
	}

	// tab reaches the buttons; the second one (discard) runs with enter
	mm = m.(Model)
	mm.addPkgs = []string{"mosh"}
	mm.recount()
	mm.focusList()
	m = mm
	m, _ = m.Update(key("tab"))
	if m.(Model).panelFocus != 1 || !strings.Contains(m.View(), "run it") {
		t.Fatal("tab moves to the Changes panel")
	}
	m, _ = m.Update(key("right"))
	m, _ = m.Update(key("enter"))
	m, _ = m.Update(key("enter")) // yes
	if pending() != 0 {
		t.Fatal("enter on the discard button discards")
	}
}

// TestSettingsScreen: the theme, every color and the safety and motion
// settings are managed in gennix itself.
func TestSettingsScreen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GENNIX_HOME", t.TempDir())
	defer func() {
		if th, err := themes.Load(themes.Default); err == nil {
			applyTheme(th)
		}
	}()
	m0, _ := New(&app.App{ConfirmReadable: true}, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 50})
	m, _ = m.Update(loadedMsg{ox: optindex.FromOptions("test", nil), ix: pkgindex.FromPkgs("test", nil)})
	m, _ = m.Update(key(","))
	if m.(Model).view != vSettings {
		t.Fatal(", opens the settings")
	}
	pick := func(id string) {
		t.Helper()
		mm := m.(Model)
		for i, e := range mm.entries {
			if e.kind == eSetting && e.short == id {
				mm.cursor = i
				m = mm
				m, _ = m.Update(key("enter"))
				return
			}
		}
		t.Fatalf("no row %s", id)
	}
	pick("theme:pride")
	if themeID != "pride" || themes.Chosen() != "pride" || !strings.Contains(m.View(), "▂") && !strings.Contains(m.View(), "▃") {
		t.Fatalf("choosing Pride uses and remembers it, with its flag: %s", themeID)
	}
	pick("color:accent")
	if !m.(Model).editing {
		t.Fatal("enter on a color asks for it")
	}
	mm := m.(Model)
	mm.input.SetValue("#112233")
	m = mm
	m, _ = m.Update(key("enter"))
	if got, _ := themes.Load("pride"); got.Color["accent"] != [2]string{"#112233", "#112233"} || !themes.Own("pride") {
		t.Fatalf("the color is saved as your version: %v", got.Color["accent"])
	}
	pick("reset")
	if themes.Own("pride") {
		t.Fatal("reset gives the built-in colors back")
	}
	pick("animations")
	if !m.(Model).animOff || settings.Load().Animations {
		t.Fatal("animations can be turned off")
	}
	pick("confirm-readable")
	if m.(Model).a.ConfirmReadable || settings.Load().ConfirmReadable {
		t.Fatal("the safety question can be turned off here too")
	}
}

// rowOf: the row of a program in a list (not one opened under another).
func rowOf(m Model, attr string) int {
	for i, e := range m.entries {
		if e.kind == ePkg && e.pkg.Attr == attr && !e.nested {
			return i
		}
	}
	return -1
}

// TestHistory: u opens the history instead of undoing anything; going back
// to a version or a generation is a question first, and any other key
// cancels it (u once undid a version at a single key press).
func TestHistory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: {\n}\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = m.Update(loadedMsg{ox: optindex.FromOptions("test", nil), ix: pkgindex.FromPkgs("test", nil)})
	m, cmd := m.Update(key("u"))
	if cmd != nil || m.(Model).busy != "" || m.(Model).view != vHistory {
		t.Fatalf("u opens the history and runs nothing: view %v", m.(Model).view)
	}
	// two versions and a generation, as the screen shows them
	mm := m.(Model)
	now := time.Now()
	mm.hist = []histRow{
		{ver: workspace.Version{ID: "bbbbbbbb", When: now, Message: "LC_TIME → nl_NL"}, first: true},
		{ver: workspace.Version{ID: "aaaaaaaa", When: now.Add(-time.Hour), Message: "installed: mosh"}},
		{gen: true, g: deploy.Generation{Number: 7, When: now, NixOS: "26.11", Kernel: "7.3.8"}},
	}
	mm.entries = []entry{{kind: eHist, act: 0}, {kind: eHist, act: 1}, {kind: eHist, act: 2}}
	m = mm
	hist := m.(Model).hist
	at := func(i int) {
		t.Helper()
		mm := m.(Model)
		mm.hist = hist
		mm.entries = []entry{{kind: eHist, act: 0}, {kind: eHist, act: 1}, {kind: eHist, act: 2}}
		mm.cursor = i
		m = mm
		m, _ = m.Update(key("enter"))
	}
	choice := func(label, question string) {
		t.Helper()
		mm := m.(Model)
		if mm.view != vActions {
			t.Fatalf("enter shows the choices, view %v", mm.view)
		}
		for i, e := range mm.entries {
			if e.kind == eAction && strings.HasPrefix(mm.palette[e.act].label, label) {
				mm.cursor = i
				m = mm
				var cmd tea.Cmd
				m, cmd = m.Update(key("enter"))
				if cmd != nil || m.(Model).confirmFn == nil || !strings.Contains(m.View(), question) {
					t.Fatalf("%s must ask %q first:\n%s", label, question, m.View())
				}
				m, cmd = m.Update(key("esc"))
				if cmd != nil || m.(Model).confirmFn != nil || !strings.Contains(m.View(), "Cancelled") {
					t.Fatal("another key cancels")
				}
				return
			}
		}
		t.Fatalf("no choice %q:\n%s", label, m.View())
	}
	// the latest version (not running): deploy it or undo it
	at(0)
	if v := m.View(); !strings.Contains(v, "Apply it to this machine") || !strings.Contains(v, "Undo it") {
		t.Fatalf("the latest version offers deploy and undo:\n%s", v)
	}
	choice("Undo it", "Undo version bbbbbbbb? Your files become like aaaaaaaa")
	// any older version: make the files like it
	at(1)
	choice("Make my files like this version", "Make your files like version aaaaaaaa?")
	// a generation: run it
	at(2)
	choice("Run generation 7", "Run generation 7 on this machine?")
}

// TestPopupClick: the question's Yes and No can be clicked; ←→ and enter
// choose too.
func TestPopupClick(t *testing.T) {
	m0, _ := New(&app.App{}, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	ran := 0
	mm := m.(Model)
	mm.ask("Do it?", nil, func(*Model) tea.Cmd { ran++; return nil })
	m = mm
	g := m.(Model).geom()
	click := func(x int) {
		m, _ = m.Update(tea.MouseMsg{X: x, Y: g.btnY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	}
	click(g.no[0] + 1)
	if ran != 0 || m.(Model).confirmFn != nil {
		t.Fatal("clicking No cancels")
	}
	mm = m.(Model)
	mm.ask("Do it?", nil, func(*Model) tea.Cmd { ran++; return nil })
	m = mm
	if v := m.View(); !strings.Contains(v, "Are you sure?") || !strings.Contains(v, "Yes") {
		t.Fatalf("the popup shows:\n%s", v)
	}
	click(g.yes[0] + 2)
	if ran != 1 {
		t.Fatal("clicking Yes runs it")
	}
	mm = m.(Model)
	mm.ask("Do it?", nil, func(*Model) tea.Cmd { ran++; return nil })
	m = mm
	m, _ = m.Update(key("right"))
	m, _ = m.Update(key("enter"))
	if ran != 1 {
		t.Fatal("→ chooses No; enter takes it")
	}
}

// TestFocusRoute: the route of k9s and lazygit. A list starts with the focus
// (letters are commands); / types in the field; enter keeps the search and
// goes to the results; esc is one step back each time, and finally quits.
func TestFocusRoute(t *testing.T) {
	m0, _ := New(&app.App{}, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m, _ = m.Update(loadedMsg{ox: optindex.FromOptions("test", nil), ix: pkgindex.FromPkgs("test", []pkgindex.Pkg{{Attr: "mosh"}, {Attr: "htop"}})})
	m, _ = m.Update(key("p"))
	if mm := m.(Model); mm.view != vPkgs || mm.typing() {
		t.Fatal("Software starts in the list")
	}
	m, _ = m.Update(key("/"))
	for _, k := range "mosh" {
		m, _ = m.Update(key(string(k)))
	}
	if mm := m.(Model); !mm.typing() || mm.search.Value() != "mosh" {
		t.Fatal("/ types in the field")
	}
	m, _ = m.Update(key("enter"))
	if mm := m.(Model); mm.typing() || mm.search.Value() != "mosh" || mm.entries[mm.cursor].pkg.Attr != "mosh" {
		t.Fatal("enter keeps the search and goes to the first result")
	}
	m, _ = m.Update(key("/"))
	m, _ = m.Update(key("esc"))
	if mm := m.(Model); mm.search.Value() != "" || mm.view != vPkgs {
		t.Fatal("esc in a field with text clears it")
	}
	m, _ = m.Update(key("esc"))
	if mm := m.(Model); mm.typing() || mm.view != vPkgs {
		t.Fatal("esc in an empty field goes to the list")
	}
	m, _ = m.Update(key("esc"))
	if m.(Model).view == vPkgs {
		t.Fatal("esc in the list goes back a screen")
	}
	_, cmd := m.Update(key("esc"))
	if cmd == nil {
		t.Fatal("esc on the first screen quits (nothing waits)")
	}
}

// TestQuitWhileBusy: quitting while gennix saves asks first (it would stop
// halfway); ctrl+c too.
func TestQuitWhileBusy(t *testing.T) {
	m0, _ := New(&app.App{}, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	mm := m.(Model)
	mm.busy = "Saving 1 change(s) and checking the whole system…"
	m = mm
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd != nil || !strings.Contains(m.View(), "still busy") {
		t.Fatalf("ctrl+c while saving must ask:\n%s", m.View())
	}
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("a second ctrl+c quits")
	}
}

// TestADeploysHere: A applies to this machine inside gennix (sudo's password,
// keep it?, new users' passwords), not by leaving the TUI for gennix apply,
// which has no step for new users' passwords.
func TestADeploysHere(t *testing.T) {
	old := runDeploy
	defer func() { runDeploy = old }()
	called := make(chan bool, 1)
	runDeploy = func(ctx context.Context, a *app.App, store *configs.Store, ui flow.UI) error {
		called <- true
		return nil
	}
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ ... }: { }\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m, _ = m.Update(loadedMsg{ox: optindex.FromOptions("test", nil), ix: pkgindex.FromPkgs("test", nil)})
	m, _ = m.Update(key("A"))
	if m.(Model).dep == nil {
		t.Fatal("A must deploy inside gennix")
	}
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("the deploy steps did not start")
	}
}

// TestCollections walks the collection screens: the plan keeps a different
// value of yours until you choose the collection's, and saving ticks what
// can be shared (not users) and leaves out what belongs to one machine.
func TestCollections(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GENNIX_HOME", dir)
	cfgDir := filepath.Join(dir, "test")
	os.MkdirAll(cfgDir, 0o755)
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte(`{ pkgs, ... }: {
  time.timeZone = "UTC";
  networking.hostName = "desk";
  users.users.anna.isNormalUser = true;
  environment.systemPackages = with pkgs; [ hello ];
}
`), 0o644)
	os.MkdirAll(filepath.Join(dir, "collections"), 0o755)
	os.WriteFile(filepath.Join(dir, "collections", "office.nix"), []byte(`# Office
# What every desk has.
{ ... }: {
  services.printing.enable = true;
  time.timeZone = "Europe/Amsterdam";
}
`), 0o644)
	ox := optindex.FromOptions("test", []optindex.Option{
		{Name: "time.timeZone", Type: "null or string"},
		{Name: "services.printing.enable", Type: "boolean"},
		{Name: "networking.hostName", Type: "string"},
		{Name: "users.users.<name>.isNormalUser", Type: "boolean"},
	})
	ix := pkgindex.FromPkgs("test", []pkgindex.Pkg{{Attr: "hello"}})
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	a.UseCatalogues(ix, ox)
	m0, _ := New(a, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	m, cmd := m.Update(key("K"))
	if cmd != nil || m.(Model).view != vColls || !strings.Contains(m.View(), "Office") {
		t.Fatalf("K opens the collections:\n%s", m.View())
	}
	m, _ = m.Update(key("enter")) // the first row: Office
	mm := m.(Model)
	if mm.view != vCollPlan {
		t.Fatalf("enter on a collection shows what copying it does:\n%s", m.View())
	}
	if v := m.View(); !strings.Contains(v, "yours is kept") || !strings.Contains(v, "Copy 1 item") {
		t.Fatalf("the different time zone stays yours, the printer is added:\n%s", v)
	}
	for i, e := range mm.entries {
		if e.kind == eCollOffer && mm.coll.offers[e.act].Item.Option == "time.timeZone" {
			mm.cursor = i
		}
	}
	m = mm
	m, _ = m.Update(key(" "))
	if os.Getenv("GENNIX_SHOW") != "" {
		t.Log("\n" + m.View())
	}
	if v := m.View(); !strings.Contains(v, "replaces yours") || !strings.Contains(v, "Copy 2 items") {
		t.Fatalf("space chooses the collection's value:\n%s", v)
	}
	mm = m.(Model)
	mm.cursor = 0 // the copy row
	m = mm
	m, cmd = m.Update(key("enter"))
	if cmd != nil || m.(Model).confirmFn == nil || !strings.Contains(m.View(), "Copy 2 items of Office into test?") {
		t.Fatalf("copying asks first:\n%s", m.View())
	}
	m, _ = m.Update(key("esc"))
	// saving: back to the list, then the last row
	m, _ = m.Update(key("esc"))
	mm = m.(Model)
	if mm.view != vColls {
		t.Fatalf("esc goes back to the collections, view %v", mm.view)
	}
	mm.cursor = len(mm.entries) - 1
	m = mm
	m, _ = m.Update(key("enter"))
	mm = m.(Model)
	if mm.view != vCollPick {
		t.Fatalf("the last row starts saving:\n%s", m.View())
	}
	v := m.View()
	for _, want := range []string{"☑ time.timeZone", "☑ software: hello", "☐ users.users.anna.isNormalUser", "networking.hostName: belongs to one machine"} {
		if !strings.Contains(v, want) {
			t.Fatalf("saving lists %q:\n%s", want, v)
		}
	}
	m, _ = m.Update(key("enter")) // the save row asks a name
	if mm := m.(Model); mm.promptKind != "collname" || !strings.Contains(m.View(), "Name of the collection") {
		t.Fatalf("the save row asks a name:\n%s", m.View())
	}
	mm = m.(Model)
	mm.input.SetValue("Desk basics")
	m = mm
	m, _ = m.Update(key("enter"))
	if m.(Model).promptKind != "colldesc" {
		t.Fatalf("then what it is for:\n%s", m.View())
	}
	m = drive(t, m, "enter") // (empty is fine): saves
	if !strings.Contains(m.View(), "Desk basics") {
		t.Fatalf("the new collection is listed:\n%s", m.View())
	}
	src, err := os.ReadFile(filepath.Join(dir, "collections", "desk-basics.nix"))
	if err != nil || !strings.Contains(string(src), "# Desk basics") || !strings.Contains(string(src), "hello") || strings.Contains(string(src), "anna") || strings.Contains(string(src), "desk\"") {
		t.Fatalf("saved without the user and the host name: %v\n%s\n%s", err, src, m.View())
	}
	if got := collID("Office laptop (2026)"); got != "office-laptop-2026" {
		t.Errorf("collID = %q", got)
	}
}

// TestOldListsWarn: lists without a NixOS release to follow (a flake) warn
// in the header when they are over a month old, and R refreshes.
func TestOldListsWarn(t *testing.T) {
	t.Setenv("GENNIX_HOME", t.TempDir())
	ox := optindex.FromOptions("test", nil)
	ix := pkgindex.FromPkgs("test", nil)
	m0, _ := New(&app.App{}, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: 200, Height: 30})
	m, _ = m.Update(loadedMsg{ox: ox, ix: ix})
	m, _ = m.Update(syncMsg{}) // the background comparison is done
	if strings.Contains(m.View(), "! lists") {
		t.Fatal("fresh lists do not warn")
	}
	ox.Updated = time.Now().AddDate(0, 0, -40)
	if !strings.Contains(m.View(), "lists 40 days old · R refreshes") {
		t.Fatalf("old lists warn:\n%s", m.View())
	}
}

// outsideModel: a versioned configuration with edits made outside gennix
// (a changed configuration.nix and a new file).
func outsideModel(t *testing.T, width int) Model {
	t.Helper()
	home := t.TempDir()
	t.Setenv("GENNIX_HOME", home)
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "configuration.nix"), []byte("{ pkgs, ... }: {\n  environment.systemPackages = [ ];\n}\n"), 0o644)
	if err := workspace.EnsureRepo(home); err != nil {
		t.Fatal(err)
	}
	cfgDir := filepath.Join(home, "test")
	if _, _, err := workspace.Init(src, cfgDir, "start", false); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(cfgDir, "configuration.nix"), []byte("{ pkgs, ... }: {\n  environment.systemPackages = [ (pkgs.callPackage ./pkgs/x.nix { }) ];\n}\n"), 0o644)
	os.MkdirAll(filepath.Join(cfgDir, "pkgs"), 0o755)
	os.WriteFile(filepath.Join(cfgDir, "pkgs", "x.nix"), []byte("{ hello }: hello\n"), 0o644)
	a := &app.App{SystemConfig: filepath.Join(cfgDir, "configuration.nix"), ConfigName: "test"}
	m0, _ := New(a, configs.Open())
	var m tea.Model = m0
	m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 30})
	m, _ = m.Update(loadedMsg{ox: optindex.FromOptions("test", nil), ix: pkgindex.FromPkgs("test", nil)})
	mm := m.(Model)
	mm.busy = ""
	return mm
}

// TestOutsideEdits: files edited outside gennix show in the header; s asks
// for a description (one is suggested) after listing the files; r asks
// before throwing them away; A says to save them first.
func TestOutsideEdits(t *testing.T) {
	m := outsideModel(t, 120)
	if len(m.outside) != 2 {
		t.Fatalf("outside edits: %v", m.outside)
	}
	if h := ansi.Strip(m.header()); !strings.Contains(h, "2 files edited outside gennix") {
		t.Errorf("header:\n%s", h)
	}
	if f := ansi.Strip(m.footer()); !strings.Contains(f, "save edits") || !strings.Contains(f, "discard edits") {
		t.Errorf("footer:\n%s", f)
	}
	// A: save them first
	var tm tea.Model = m
	tm, _ = tm.Update(key("A"))
	if mm := tm.(Model); mm.dep != nil || !strings.Contains(mm.status, "edited outside gennix") {
		t.Errorf("A must ask to save the edits first: %q", mm.status)
	}
	// s: the files, and a suggested description
	tm, _ = tm.Update(key("s"))
	mm := tm.(Model)
	if mm.promptKind != "savemsg" || !mm.editing {
		t.Fatalf("s must ask for a description: %q", mm.promptKind)
	}
	if v := mm.input.Value(); v != "Edit configuration.nix; add pkgs/x.nix" {
		t.Errorf("suggested description: %q", v)
	}
	if !strings.Contains(mm.result, "configuration.nix (+1 −1)") || !strings.Contains(mm.result, "pkgs/x.nix (new, 1 line)") {
		t.Errorf("the files and their changes:\n%s", mm.result)
	}
	if f := ansi.Strip(mm.footer()); !strings.Contains(f, "What did you change?") {
		t.Errorf("prompt footer:\n%s", f)
	}
	tm, _ = tm.Update(key("esc"))
	// r: asks, naming the files; new files are left alone
	tm, _ = tm.Update(key("r"))
	mm = tm.(Model)
	if mm.confirmFn == nil || !strings.Contains(mm.confirmQ, "configuration.nix") || !strings.Contains(mm.confirmQ, "left alone") {
		t.Errorf("r must ask first: %q", mm.confirmQ)
	}
}

// TestDeployOffersSave: a deploy stopped by edits outside gennix offers to
// save them right there.
func TestDeployOffersSave(t *testing.T) {
	old := runDeploy
	defer func() { runDeploy = old }()
	m := outsideModel(t, 120)
	runDeploy = func(ctx context.Context, a *app.App, store *configs.Store, ui flow.UI) error {
		return fmt.Errorf("%v\nNothing on your system was changed.", workspace.Clean(a.Dir()))
	}
	m.startDeploy()
	var tm tea.Model = m
	for i := 0; i < 20 && tm.(Model).dep.phase != "done"; i++ {
		tm, _ = tm.Update(<-tm.(Model).dep.ch)
	}
	if v := ansi.Strip(tm.View()); !strings.Contains(v, "save those edits now") {
		t.Fatalf("no offer to save:\n%s", v)
	}
	tm, _ = tm.Update(key("s"))
	if mm := tm.(Model); mm.dep != nil || mm.promptKind != "savemsg" {
		t.Errorf("s must close the deploy and ask for a description")
	}
}

// TestDeployViewWraps: every line stays inside the box, also a long error
// of several lines, at 80 and at 200 columns.
func TestDeployViewWraps(t *testing.T) {
	long := "these files changed outside gennix (or by an interrupted change) and are not saved as a version: configuration.nix, pkgs/craft-app.nix, pkgs/craft-apps.nix\n" +
		"Save them first with: gennix save \"what you changed\"   or throw them away with: gennix discard\nNothing on your system was changed."
	for _, w := range []int{80, 200} {
		m := updateModel(t, w, drift.Current, nil)
		m.dep = &deployState{title: "Deploying t480s", failed: "Not deployed (see above).", phase: "done", err: fmt.Errorf("%s", long),
			lines: []string{"Deploying configuration \"t480s\"", strings.Repeat("x", 300), "", "✗ " + long}}
		lines := strings.Split(m.View(), "\n")
		if len(lines) != 30 {
			t.Errorf("%d columns: %d lines, want 30", w, len(lines))
		}
		joined := ""
		for i, l := range lines {
			p := ansi.Strip(l)
			if lipgloss.Width(l) > w {
				t.Errorf("%d columns: line %d is %d wide: %q", w, i, lipgloss.Width(l), p)
			}
			if i > 0 && i < len(lines)-2 && !strings.HasPrefix(p, "│") && !strings.HasPrefix(p, "╭") && !strings.HasPrefix(p, "╰") {
				t.Errorf("%d columns: line %d is outside the box: %q", w, i, p)
			}
			joined += strings.TrimSpace(strings.Trim(p, "│ ")) + " "
		}
		if !strings.Contains(joined, "gennix discard") {
			t.Errorf("%d columns: the end of the error is missing", w)
		}
	}
}
