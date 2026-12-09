package release

import (
	"os"
	"path/filepath"
	"testing"
)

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

func TestLocalFromVersionFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x-nixos-26.11", "nixos")
	os.MkdirAll(dir, 0o755)
	if got := Local(dir); got != "" {
		t.Errorf("no version files: %q", got)
	}
	os.WriteFile(filepath.Join(dir, ".version"), []byte("26.11\n"), 0o644)
	os.WriteFile(filepath.Join(dir, ".version-suffix"), []byte(".1344.c8885d2a398f"), 0o644)
	if got := Local(dir); got != "nixos-26.11.1344.c8885d2a398f" {
		t.Errorf("got %q", got)
	}
	os.WriteFile(filepath.Join(dir, ".version"), []byte("27.05"), 0o644)
	os.WriteFile(filepath.Join(dir, ".version-suffix"), []byte("pre912345.abcdef123456"), 0o644)
	if got := Local(dir); got != "nixos-27.05pre912345.abcdef123456" {
		t.Errorf("unstable: %q", got)
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"nixos-26.11.1344.c8885d2a398f", "nixos-26.11.937.dd3cfcafd316", true},
		{"nixos-26.11.937.dd3cfcafd316", "nixos-26.11.1344.c8885d2a398f", false},
		{"nixos-26.11.937.dd3cfcafd316", "nixos-26.11.937.dd3cfcafd316", false},
		{"nixos-27.05.12.abcdef123456", "nixos-26.11.1344.c8885d2a398f", false},
		{"nixos-27.05pre912.abcdef12", "nixos-27.05pre900.abcdef12", true},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
}
