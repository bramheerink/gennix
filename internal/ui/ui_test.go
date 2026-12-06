package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"gennix/internal/app"
	"gennix/internal/configs"
	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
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
	if v := m.View(); !strings.Contains(v, "Type yes") || !strings.Contains(v, "github:someone/cfg") {
		t.Fatalf("T does not ask:\n%s", v)
	}
	m, _ = m.Update(key("n"))
	m, _ = m.Update(key("o"))
	m, _ = m.Update(key("enter"))
	if v := m.View(); !strings.Contains(v, "Not allowed") || a.Untrusted == "" {
		t.Fatalf("anything but yes must keep it unreviewed:\n%s", v)
	}
}
