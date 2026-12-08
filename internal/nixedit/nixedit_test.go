package nixedit

import "testing"

// TestEnsureArg: pkgs is added where people write it.
func TestEnsureArg(t *testing.T) {
	for in, want := range map[string]string{
		"{ config, ... }:\n{ }\n":                "{ config, pkgs, ... }:\n{ }\n",
		"{ config, lib, ... }: { }":              "{ config, lib, pkgs, ... }: { }",
		"{\n  config,\n  lib,\n  ...\n}:\n{ }\n": "{\n  config,\n  lib,\n  pkgs,\n  ...\n}:\n{ }\n",
		"{ config }: { }":                        "{ config, pkgs }: { }",
		"{ config, pkgs, ... }: { }":             "{ config, pkgs, ... }: { }",
	} {
		if got := string(EnsureArg([]byte(in), "pkgs")); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}
