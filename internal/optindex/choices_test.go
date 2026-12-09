package optindex

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestChoices: options with a fixed set of values get a picker; the local
// sources (locales, time zones, keyboard, keymaps) are found on NixOS.
func TestChoices(t *testing.T) {
	for _, tc := range []struct {
		o    Option
		want string
	}{
		{Option{Name: "boot.loader.systemd-boot.consoleMode", Type: `one of "0", "1", "2", "5", "auto", "max", "keep"`}, "auto"},
		{Option{Name: "i18n.defaultLocale", Type: "string"}, "th_TH.UTF-8"},
		{Option{Name: "i18n.extraLocaleSettings.LC_TIME", Type: "string"}, "nl_NL.UTF-8"},
		{Option{Name: "time.timeZone", Type: "null or string without spaces"}, "Asia/Bangkok"},
		{Option{Name: "services.xserver.xkb.layout", Type: "string"}, "us"},
		{Option{Name: "services.xserver.xkb.options", Type: "string"}, "caps:escape"},
		{Option{Name: "console.keyMap", Type: "string or path"}, "us"},
	} {
		choices, _, ok := tc.o.Choices()
		if !ok && strings.Contains(tc.o.Name, "xkb") && !hasData("/nix/store/*-xkeyboard-config-*/share/X11/xkb/rules/base.lst") || !ok && tc.o.Name == "console.keyMap" && !hasData("/nix/store/*-kbd-*/share/keymaps") {
			t.Logf("%s: no keyboard data in this Nix store (not NixOS?), skipped", tc.o.Name)
			continue
		}
		if !ok {
			t.Errorf("%s: no choices", tc.o.Name)
			continue
		}
		found := false
		for _, c := range choices {
			found = found || c.Value == tc.want
		}
		if !found {
			t.Errorf("%s: %q not among %d choices", tc.o.Name, tc.want, len(choices))
		} else {
			t.Logf("%-45s %4d choices", tc.o.Name, len(choices))
		}
	}
	bad, near := Option{Name: "time.timeZone", Type: "string"}.CheckChoice("Asia/Bankok")
	if bad != "Asia/Bankok" || len(near) == 0 || near[0] != "Asia/Bangkok" {
		t.Errorf("a typo must be caught with a suggestion: %q %v", bad, near)
	}
	if bad, _ := (Option{Name: "services.xserver.xkb.layout", Type: "string"}).CheckChoice("us,th"); bad != "" {
		t.Errorf("a list of valid layouts was refused at %q", bad)
	}
}

// TestDomains: which kind of value an option takes.
func TestDomains(t *testing.T) {
	for _, tc := range []struct {
		name, typ, want string
		list            bool
	}{
		{"users.users.alice.extraGroups", "list of string", "group", true},
		{"services.nginx.user", "string", "user", false},
		{"services.nextcloud.config.dbuser", "string", "", false},
		{"services.gitea.database.user", "string", "", false}, // a database user, not a system user
		{"services.prometheus.scrapeConfigs.*.scrape_interval", "string", "", false},
		{"boot.kernelModules", "(attribute set of boolean) or (list of string) convertible to it", "kernel-module", true},
		{"fileSystems.\"/\".fsType", "string", "fstype", false},
		{"services.xserver.videoDrivers", "list of string", "video-driver", true},
		{"nix.settings.experimental-features", "list of string", "xp-feature", true},
		{"networking.nat.externalInterface", "null or string", "net-iface", false},
		{"services.postgresql.package", "package", "package", false},
		{"environment.systemPackages", "list of package", "package", true},
		{"system.autoUpgrade.dates", "string", "calendar", false},
		{"networking.hostName", "string", "", false}, // free text
	} {
		d, ok := Option{Name: tc.name, Type: tc.typ}.DomainOf()
		if !ok && tc.want != "" || ok && d.Name != tc.want || ok && d.List != tc.list {
			t.Errorf("%s (%s): got %q list=%v ok=%v, want %q list=%v", tc.name, tc.typ, d.Name, d.List, ok, tc.want, tc.list)
		}
	}
}

// TestStem: the fast stem gives what the regular expression gave.
func TestStem(t *testing.T) {
	re := regexp.MustCompile(`(ing|er|ers|or|ors|s|ic|ically|ion|ions)$`)
	for _, w := range []string{"automatically", "options", "option", "printing", "printers", "monitor", "monitors", "users", "basic", "logic", "versions", "process", "access", "graphic", "graphics", "session"} {
		if got, want := stem(w), re.ReplaceAllString(w, ""); got != want {
			t.Errorf("%s: %q, want %q", w, got, want)
		}
	}
}

// hasData: the Nix store has a package matching pattern (on NixOS the
// keyboard data always is; elsewhere only after nix-shell fetched it).
func hasData(pattern string) bool {
	m, _ := filepath.Glob(pattern)
	return len(m) > 0
}
