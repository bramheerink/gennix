package optindex

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	const port = "16 bit unsigned integer; between 0 and 65535 (both inclusive)"
	for _, tc := range []struct {
		typ string
		val any
		bad string // part of the error; "" = accepted
	}{
		{"boolean", true, ""},
		{"boolean", "yes", "expects boolean"},
		{"boolean", nil, "cannot be empty"},
		{"null or boolean", nil, ""},
		{"signed integer", 1.5, "whole number"},
		{"signed integer", -3.0, ""},
		{port, 22.0, ""},
		{port, 70000.0, "between 0 and 65535"},
		{port, -1.0, "between 0 and 65535"},
		{"null or " + port, 70000.0, "between 0 and 65535"},
		{"list of " + port, []any{22.0, 80000.0}, "item 2 (80000): must be between"},
		{"integer between 300 and 399 (both inclusive)", 301.0, ""},
		{"positive integer, meaning >0", 0.0, "more than 0"},
		{"null or (positive integer, meaning >0)", 4.0, ""},
		{"unsigned integer, meaning >=0", -1.0, "0 or more"},
		{"nonzero signed integer, meaning !=0", 0.0, "cannot be 0"},
		{"nonnegative integer or floating point number, meaning >=0", 0.5, ""},
		{"nonnegative integer or floating point number, meaning >=0", -0.5, "expects"},
		{"positive integer, meaning >0, or string", "auto", ""},
		{"floating point number", 0.25, ""},
		{"one of \"a\", \"b\"", "a", ""},
		{"one of \"a\", \"b\"", "c", "must be one of"},
		{"string without spaces", "New York", "cannot contain spaces"},
		{"string", 3.0, "expects string"},
		{"absolute path", "/etc/x", ""},
		{"absolute path", "etc/x", "absolute path"},
		{"null or absolute path", nil, ""},
		{"absolute path not in the Nix store", "/nix/store/abc-secret", "outside the Nix store"},
		{"list of absolute path", []any{"/a", "b"}, "item 2"},
		{"string matching the pattern [0-9]+[KMGT]?", "512M", ""},
		{"null or string matching the pattern [0-9]+[KMGT]?", "lots", "must match the pattern"},
		{"string matching the pattern [[:xdigit:]]{6}", "00ff00", ""},
		{"string matching the pattern [[:xdigit:]]{6}", "00ff0g", "must match"},
		{"null or string matching the pattern ([0-9]{1,3}\\.){3}[0-9]{1,3}(/[0-9]{1,2})?", "10.0.0.1/24", ""},
		{"non-empty (list of string matching the pattern [A-Za-z0-9_-]+)", []any{}, "at least one"},
		{"non-empty string", "", "cannot be empty"},
		{"attribute set of " + port, map[string]any{"web": 99999.0}, "web: must be between"},
		{"signed integer or string matching the pattern [0-9]+%", "50%", ""},
		{"signed integer or string matching the pattern [0-9]+%", "half", "expects"},
		// what it cannot read, it leaves to NixOS
		{"string matching the pattern .*://?.*$ or non-empty (list of string matching the pattern .*://?.*$)", "x", ""},
		{"(list of absolute path) or absolute path convertible to it", "nope", ""},
		{"lazy attribute set of raw value", nil, ""},
		{"submodule", "anything", ""},
		{"16 bit unsigned integer; between 0 and 65535 (both inclusive) or value \"auto\" (singular enum)", "auto", ""},
	} {
		err := Option{Name: "x", Type: tc.typ}.Validate(tc.val)
		switch {
		case tc.bad == "" && err != nil:
			t.Errorf("%s / %v: unexpected error: %v", tc.typ, tc.val, err)
		case tc.bad != "" && err == nil:
			t.Errorf("%s / %v: accepted, want %q", tc.typ, tc.val, tc.bad)
		case tc.bad != "" && !strings.Contains(err.Error(), tc.bad):
			t.Errorf("%s / %v: error %q, want %q", tc.typ, tc.val, err, tc.bad)
		}
	}
	if err := (Option{Name: "x", Type: "string", ReadOnly: true}).Validate("a"); err == nil {
		t.Error("read-only accepted")
	}
}

// notLiteral: defaults in the catalogue that are Nix code or prose written as
// a string, or that NixOS itself would reject if they were ever used ("" or a
// relative name for an absolute path; nixos-26.11).
var notLiteral = map[string]bool{
	"boot.zfs.pools.<name>.devNodes":                                true,
	"hardware.facter.detected.boot.disk.kernelModules":              true,
	"hardware.facter.detected.boot.graphics.kernelModules":          true,
	"hardware.facter.detected.boot.initrd.networking.kernelModules": true,
	"hardware.facter.detected.boot.keyboard.kernelModules":          true,
	"services.birdwatcher.settings":                                 true,
	"services.couchdb.argsFile":                                     true,
	`services.dovecot2.settings."passdb pam".args`:                  true,
	"services.erigon.secretJwtPath":                                 true,
	"services.prometheus.exporters.unpoller.loki.pass":              true,
	"services.quicktun.<name>.privateKeyFile":                       true,
	"services.tremor-rs.tremorLibDir":                               true,
	"services.unpoller.loki.pass":                                   true,
}

// TestValidateDefaults (manual, GENNIX_CATALOGUE=<options-….json>): every
// default NixOS itself ships must pass, so the check never rejects a value
// NixOS accepts.
func TestValidateDefaults(t *testing.T) {
	path := os.Getenv("GENNIX_CATALOGUE")
	if path == "" {
		t.Skip("set GENNIX_CATALOGUE to an options-<channel>.json")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var opts []Option
	if err := json.Unmarshal(b, &opts); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, o := range opts {
		var v any
		if o.ReadOnly || o.Default == "" || json.Unmarshal([]byte(o.Default), &v) != nil {
			continue
		}
		// the catalogue also holds defaults as Nix code (config.x, "${pkgs.y}/bin",
		// "Config file generated from …"): only literal values count
		if v == nil || strings.Contains(o.Default, "${") {
			continue // null: "must be set"; ${…}: Nix code
		}
		if s, ok := v.(string); ok && (strings.Contains(s, "${") || !strings.Contains(o.Type, "string") && !strings.Contains(o.Type, "path") || strings.Contains(s, " ") && strings.Contains(o.Type, "path")) {
			continue
		}
		if notLiteral[o.Name] {
			continue
		}
		n++
		if err := o.Validate(v); err != nil {
			t.Errorf("default %s of %s: %v", o.Default, o.Type, err)
		}
	}
	t.Logf("%d defaults checked", n)
}
