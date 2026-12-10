package nixsrc

import "testing"

func TestFetchesAndFormals(t *testing.T) {
	src := []byte(`{ config, pkgs, ... }:

let
  nixos-hardware = builtins.fetchGit {
    url = "https://github.com/NixOS/nixos-hardware.git";
    ref = "master";
  };
  extra = fetchTarball "https://example.org/x.tar.gz";
in
{
  imports = [ "${nixos-hardware}/lenovo/thinkpad/x1/6th-gen" ];
  networking.hostName = "box";
}
`)
	f, err := ParseBytes("/cfg/configuration.nix", src)
	if err != nil || f.HasError {
		t.Fatal(err)
	}
	if !f.HasFormals || len(f.Formals) != 2 || f.Formals[0] != "config" || f.Formals[1] != "pkgs" {
		t.Errorf("formals = %v", f.Formals)
	}
	if len(f.Fetches) != 2 {
		t.Fatalf("fetches = %+v", f.Fetches)
	}
	h := f.Fetches[0]
	if h.Name != "nixos-hardware" || h.Fn != "fetchGit" || h.URL != "https://github.com/NixOS/nixos-hardware.git" || h.Ref != "master" || h.Line != 4 {
		t.Errorf("fetch 0 = %+v", h)
	}
	if string(src[h.Start:h.Start+17]) != "builtins.fetchGit" {
		t.Errorf("range starts at %q", src[h.Start:h.Start+17])
	}
	if x := f.Fetches[1]; x.Name != "extra" || x.Fn != "fetchTarball" || x.URL != "https://example.org/x.tar.gz" {
		t.Errorf("fetch 1 = %+v", x)
	}
	if len(f.External) != 1 {
		t.Errorf("external imports = %v", f.External)
	}
}
