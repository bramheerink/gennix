// Package settings keeps gennix's own preferences in
// ~/.config/gennix/settings, one "key = value" per line.
package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Settings are gennix's own preferences.
type Settings struct {
	// ConfirmReadable: ask before writing text typed into a setting, since
	// every user on the machine can read it (the Nix store is world-readable).
	ConfirmReadable bool
	// Animations: moving decorations (the waving flag of a theme). Off for
	// people who prefer no motion.
	Animations bool
}

// Known lists the settings with what they do, for "gennix settings".
var Known = map[string]string{
	"confirm-readable": "on: ask for confirmation before writing text you typed into a setting, because every user on this machine can read it (the Nix store is world-readable). off: only warn.",
	"animations":       "on: decorations may move (the waving flag of the Pride theme). off: everything stands still.",
}

var defaults = map[string]string{"confirm-readable": "on", "animations": "on"}

// Path is the settings file ("" when there is no home directory).
func Path() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "gennix", "settings")
}

// Load reads the settings; a missing or unreadable file gives the defaults.
func Load() Settings {
	v := values()
	return Settings{ConfirmReadable: v["confirm-readable"] != "off", Animations: v["animations"] != "off"}
}

func values() map[string]string {
	v := map[string]string{}
	for k, d := range defaults {
		v[k] = d
	}
	b, err := os.ReadFile(Path())
	if err != nil {
		return v
	}
	for _, l := range strings.Split(string(b), "\n") {
		k, val, ok := strings.Cut(l, "=")
		k = strings.TrimSpace(k)
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		if _, known := Known[k]; known {
			v[k] = strings.TrimSpace(val)
		}
	}
	return v
}

// Show lists every setting with its value and meaning.
func Show() string {
	v := values()
	keys := make([]string, 0, len(Known))
	for k := range Known {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	fmt.Fprintf(&b, "gennix settings (%s):\n", Path())
	for _, k := range keys {
		fmt.Fprintf(&b, "  %-18s %-4s %s\n", k, v[k], Known[k])
	}
	b.WriteString("Change one with: gennix settings set <name> on|off\n")
	return b.String()
}

// Set changes one setting and writes the file.
func Set(key, val string) error {
	if _, ok := Known[key]; !ok {
		return fmt.Errorf("unknown setting %q; see: gennix settings", key)
	}
	if val != "on" && val != "off" {
		return fmt.Errorf("%s is on or off, not %q", key, val)
	}
	v := values()
	v[key] = val
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# gennix settings: gennix settings set <name> on|off\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "%s = %s\n", k, v[k])
	}
	p := Path()
	if p == "" {
		return fmt.Errorf("no home directory to keep settings in")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(b.String()), 0o644)
}
