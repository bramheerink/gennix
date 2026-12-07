package pkgindex

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestRanking holds the catalogue to what blind judgements of search results
// taught (see tools/catalog). It runs against the cached package list of the
// channel (GENNIX_CHANNEL, default nixos-26.11) and the embedded overlay; a
// catalogue refresh must pass it before it is committed.
func TestRanking(t *testing.T) {
	channel := os.Getenv("GENNIX_CHANNEL")
	if channel == "" {
		channel = "nixos-26.11"
	}
	ix, err := Load(channel)
	if err != nil {
		t.Skipf("no cached package list for %s (run gennix once): %v", channel, err)
	}
	attrs := func(ps []Pkg) []string {
		var out []string
		for _, p := range ps {
			out = append(out, p.Attr)
		}
		return out
	}
	inTop := func(q string, n int, any ...string) {
		t.Helper()
		got := attrs(ix.Search(q, n))
		for _, a := range any {
			for _, g := range got {
				if g == a {
					return
				}
			}
		}
		t.Errorf("%q: none of %v in the top %d: %v", q, any, n, got)
	}
	notInTop := func(q string, n int, bad ...string) {
		t.Helper()
		for _, g := range attrs(ix.Search(q, n)) {
			for _, b := range bad {
				if g == b || strings.HasPrefix(g, b+"_") {
					t.Errorf("%q: %s is in the top %d", q, g, n)
				}
			}
		}
	}
	inTop("web browser", 3, "firefox")
	notInTop("web browser", 5, "lynx", "w3m", "elinks")
	inTop("video player", 3, "vlc")
	notInTop("video player", 5, "ffmpeg")
	inTop("image editor", 3, "gimp")
	notInTop("image editor", 5, "squashfs-tools", "imagemagick")
	inTop("pdf viewer", 3, "evince", "kdePackages.okular", "papers")
	inTop("password manager", 3, "keepassxc")
	inTop("terminal emulator", 3, "kitty", "alacritty", "ghostty", "kdePackages.konsole", "gnome-terminal", "wezterm")
	notInTop("music player", 5, "mpd", "audacious-plugins")
	inTop("office suite", 1, "libreoffice", "libreoffice-fresh", "libreoffice-still")
	notInTop("office suite", 5, "wv2")
	inTop("download videos", 3, "yt-dlp")
	inTop("ebook reader", 3, "calibre", "foliate")
	inTop("email client", 2, "thunderbird")
	inTop("file manager", 3, "kdePackages.dolphin", "nautilus", "thunar", "xfce.thunar")
	inTop("screenshot", 3, "flameshot", "gnome-screenshot", "kdePackages.spectacle")
	notInTop("screenshot", 5, "fastfetch", "screenfetch", "neofetch")
	// asked for by name, a library or a variant is found
	inTop("python313Packages.requests", 1, "python313Packages.requests")
	inTop("libreoffice-stable", 1, "libreoffice-stable")
	inTop("requests", 3, "python313Packages.requests", "python314Packages.requests")
	// one entry per program
	for _, q := range []string{"office suite", "download videos", "video player"} {
		seen := map[string]bool{}
		for _, p := range ix.Search(q, 5) {
			if f := Family(p.Attr); seen[f] {
				t.Errorf("%q: two variants of %s in the top 5", q, f)
			} else {
				seen[f] = true
			}
		}
	}
	// browsing: the flagship apps are on a group's first page
	for g, want := range map[string][]string{
		"Graphics & Photos":   {"gimp", "inkscape", "krita"},
		"Internet & Browsers": {"firefox"},
		"Security & Privacy":  {"keepassxc"},
		"Office & Writing":    {"libreoffice"},
	} {
		page, total := ix.Browse(g, "app", 0, 12)
		got := strings.Join(attrs(page), " ")
		for _, w := range want {
			if !strings.Contains(" "+got+" ", " "+w+" ") && !strings.Contains(got, w+"-") {
				t.Errorf("%s (%d apps): %s not on the first page: %s", g, total, w, got)
			}
		}
	}
	// a key press in the search field must stay fast
	start := time.Now()
	for _, q := range []string{"p", "pd", "pdf", "pdf ", "pdf v", "pdf vi", "pdf viewer"} {
		ix.Search(q, 300)
	}
	if per := time.Since(start) / 7; per > 60*time.Millisecond && !raceDetector {
		t.Errorf("searching takes %v per letter", per)
	} else {
		t.Logf("%v per typed letter over %d packages", per, len(ix.Pkgs))
	}
}
