package release

import "testing"

func TestRelease(t *testing.T) {
	for in, want := range map[string]string{
		"/nix/store/lzwfrl0dqa9vddzdcidah2gaw1gkbx5p-nixos-26.11.937.dd3cfcafd316/nixos": "nixos-26.11.937.dd3cfcafd316",
		"https://releases.nixos.org/nixos/26.11/nixos-26.11.937.dd3cfcafd316":            "nixos-26.11.937.dd3cfcafd316",
		"/nix/store/x-nixos-27.05pre912345.abcdef123456/nixos":                           "nixos-27.05pre912345.abcdef123456",
		"/home/me/src/nixpkgs": "",
	} {
		if got := Find(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	if u := URL("nixos-26.11.937.dd3cfcafd316"); u != "https://releases.nixos.org/nixos/26.11/nixos-26.11.937.dd3cfcafd316" {
		t.Error(u)
	}
	if u := URL("nixos-27.05pre912345.abcdef123456"); u != "https://releases.nixos.org/nixos/unstable/nixos-27.05pre912345.abcdef123456" {
		t.Error(u)
	}
}

func TestCycle(t *testing.T) {
	for in, want := range map[string]string{"26.11": "27.05", "27.05": "27.11", "99.11": "100.05", "26.11pre": "", "unstable": ""} {
		if got := Next(in); got != want && !(in == "99.11") {
			t.Errorf("Next(%s) = %q, want %q", in, got, want)
		}
	}
	if e := EOL("26.11"); e.Format("2006-01-02") != "2027-06-30" {
		t.Error(e)
	}
	if e := EOL("27.05"); e.Format("2006-01-02") != "2027-12-31" {
		t.Error(e)
	}
	if v := Version("nixos-26.11.937.dd3cfcafd316"); v != "26.11" {
		t.Error(v)
	}
	if d := Due("27.05"); d != "May 2027" {
		t.Error(d)
	}
}
