// Package buildinfo says which gennix this is: the version, and the commit
// and date it was built from (recorded by Go when building in the git tree).
package buildinfo

import (
	"runtime/debug"
	"time"
)

// Version of gennix.
const Version = "0.9alpha"

// commit and date can be set when building without git (the Nix build does:
// -X gennix/internal/buildinfo.commit=… -X gennix/internal/buildinfo.date=20261210).
var commit, date string

// Commit is the short commit hash the binary was built from ("" = unknown),
// with "+" when the tree had changes that were not committed.
func Commit() string {
	if commit != "" {
		return commit
	}
	c, _, dirty := vcs()
	if len(c) > 7 {
		c = c[:7]
	}
	if c != "" && dirty {
		c += "+"
	}
	return c
}

// Date of that commit, as 20261210 ("" = unknown).
func Date() string {
	if date != "" {
		return date
	}
	_, t, _ := vcs()
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("20060102")
}

// String: "v0.9alpha · build 87f68f1 · 20261210".
func String() string {
	s := "v" + Version
	if c := Commit(); c != "" {
		s += " · build " + c
	}
	if d := Date(); d != "" {
		s += " · " + d
	}
	return s
}

func vcs() (rev string, at time.Time, dirty bool) {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "", time.Time{}, false
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.time":
			at, _ = time.Parse(time.RFC3339, s.Value)
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	return rev, at, dirty
}
