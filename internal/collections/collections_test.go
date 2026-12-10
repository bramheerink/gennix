package collections

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestValue(t *testing.T) {
	cases := map[string]any{
		`true`: true, `null`: nil, `42`: 42.0, `-3`: -3.0, `(-3)`: -3.0, `1.5`: 1.5,
		`"a\"b"`: `a"b`, "''\n  x\n  y\n''": "x\ny\n",
		`[ 1 "two" [ false ] ]`: []any{1.0, "two", []any{false}},
		`[ ] # empty`: []any{},
	}
	for src, want := range cases {
		got, ok := Value(src)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("Value(%q) = %#v, %v; want %#v", src, got, ok, want)
		}
	}
	for _, bad := range []string{`pkgs.foo`, `"${x}"`, `1 + 2`, `[ a ]`, `./foo`, `{ a = 1; }`, `"open`, ``} {
		if v, ok := Value(bad); ok {
			t.Errorf("Value(%q) = %#v, want refused", bad, v)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	root := t.TempDir()
	items := []Item{
		{Option: "services.jellyfin.enable", Value: true},
		{Option: "services.jellyfin.openFirewall", Value: true},
		{Option: "time.timeZone", Value: "Europe/Amsterdam"},
		{Option: "networking.firewall.allowedTCPPorts", Value: []any{8096.0, 8920.0}},
		{Pkgs: []string{"ffmpeg", "mediainfo"}},
	}
	p, err := Write(root, "mediaserver", Render("Media server", "Jellyfin with its ports open.\nAnd tools.", items), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Write(root, "mediaserver", nil, false); err == nil {
		t.Error("Write replaced an existing collection")
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Media server" || c.Description != "Jellyfin with its ports open.\nAnd tools." {
		t.Errorf("header: %q / %q", c.Name, c.Description)
	}
	if len(c.Skipped) > 0 || len(c.Items) != len(items) {
		src, _ := os.ReadFile(p)
		t.Fatalf("items %v skipped %v\n%s", c.Items, c.Skipped, src)
	}
}

func TestSkips(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.nix")
	os.WriteFile(p, []byte(`{ config, pkgs, lib, ... }:
{
  imports = [ ./other.nix ];
  networking.hostName = "nuc";
  boot.loader.systemd-boot.enable = true;
  services.foo.enable = lib.mkIf config.services.bar.enable true;
  services.foo.dataDir = ./data;
  programs.git.enable = true;
}
`), 0o644)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Items) != 1 || c.Items[0].Option != "programs.git.enable" {
		t.Errorf("items: %v", c.Items)
	}
	if len(c.Skipped) != 5 {
		t.Errorf("skipped: %v", c.Skipped)
	}
}
