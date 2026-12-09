// Package release names NixOS releases: what a channel points at
// (nixos-26.11.937.dd3cfcafd316), where its catalogues are published, and
// which release a catalogue in gennix's cache came from.
package release

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// a release name: nixos-26.11.937.dd3cfcafd316 or nixos-27.05pre912.abcdef12
var name = regexp.MustCompile(`nixos-(\d+\.\d+)(pre)?[.]?\d+\.[0-9a-f]{7,}`)

// Find returns the release named in a path or URL, if any
// (…/nixos-26.11.937.dd3cfcafd316/nixos, releases.nixos.org/nixos/26.11/nixos-26.11.937…).
func Find(s string) string {
	all := name.FindAllString(s, -1)
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1]
}

// URL is where a release publishes its files (packages.json.br,
// options.json.br, git-revision).
func URL(rel string) string {
	m := name.FindStringSubmatch(rel)
	if m == nil {
		return ""
	}
	dir := m[1]
	if m[2] == "pre" {
		dir = "unstable"
	}
	return "https://releases.nixos.org/nixos/" + dir + "/" + rel
}

// Of reads which release a cached catalogue came from ("" = unknown).
func Of(cache string) string {
	b, _ := os.ReadFile(cache + ".release")
	return strings.TrimSpace(string(b))
}

// Record notes which release a cached catalogue came from.
func Record(cache, rel string) {
	if rel != "" {
		os.WriteFile(cache+".release", []byte(rel+"\n"), 0o644)
	}
}

// Local is the release a channel folder (the realpath of <nixpkgs>) is: from
// its name, or else from the version files inside it (a channel added by name,
// nix-channel --add https://channels.nixos.org/nixos-26.11, is a folder
// called just nixos-26.11).
func Local(nixpkgs string) string {
	if r, err := filepath.EvalSymlinks(nixpkgs); err == nil {
		nixpkgs = r
	}
	if rel := Find(nixpkgs); rel != "" {
		return rel
	}
	read := func(f string) string {
		b, _ := os.ReadFile(filepath.Join(nixpkgs, f))
		return strings.TrimSpace(string(b))
	}
	if ver, suffix := read(".version"), read(".version-suffix"); ver != "" && suffix != "" {
		if rel := "nixos-" + ver + suffix; Find(rel) == rel {
			return rel
		}
	}
	return ""
}

var serial = regexp.MustCompile(`^nixos-(\d+\.\d+)(?:pre)?[.]?(\d+)\.`)

// Newer: release a is a later build than b of the same NixOS version
// (nixos-26.11.1344… after nixos-26.11.937…); false when they cannot be compared.
func Newer(a, b string) bool {
	ma, mb := serial.FindStringSubmatch(a), serial.FindStringSubmatch(b)
	if ma == nil || mb == nil || ma[1] != mb[1] {
		return false
	}
	na, _ := strconv.Atoi(ma[2])
	nb, _ := strconv.Atoi(mb[2])
	return na > nb
}
