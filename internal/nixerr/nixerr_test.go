package nixerr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The testdata/*.txt files are real outputs of Nix 2.35 / nixpkgs 26.11 for
// small broken configurations (the .nix files next to them), with the
// configuration directory replaced by /cfg.
func TestExplain(t *testing.T) {
	td, _ := filepath.Abs("testdata")
	hints := Hints{
		SuggestOption:  func(string) []string { return []string{"services.openssh"} },
		SuggestPackage: func(string) []string { return []string{"git"} },
	}
	cases := []struct {
		file                    string
		title, where, fix, text string
	}{
		{"type", "services.openssh.enable has a value of the wrong kind", "type.nix:4", "nixtui set services.openssh.enable", "must be true or false"},
		{"notexist", "services.opensssh is not a NixOS option", "notexist.nix", "nixtui option search opensssh", "Did you mean services.openssh"},
		{"conflict", "time.timeZone is set to different values", "", "keep one of them", "other.nix:1 sets \"Europe/Amsterdam\""},
		{"unique", "boot.kernelPackages may only be set once", "", "remove all but one", "other2.nix"},
		{"undefvar", "there is no package called gitt", "undefvar.nix:4", "did you mean git", ""},
		{"attrmissing", "there is no package called gitt", "attrmissing.nix:4", "did you mean git", ""},
		{"renamedpkg", "there is no package called nodejs_18", "renamedpkg.nix:4", "", ""},
		{"syntax", "the file is not valid Nix: unexpected '=', expecting ';'", "syntax.nix:5", "a ';' is probably missing", ""},
		{"removed", "boot.loader.raspberryPi no longer exists in this NixOS version", "removed.nix", "nixtui unset boot.loader.raspberryPi", "raspberryPi boot loader has been removed"},
		{"unfree", "vscode-1.148.0 is not free software", "", "nixtui set nixpkgs.config.allowUnfree true", ""},
		{"recursion", "networking.hostName depends on itself", "", "config.networking.hostName", ""},
		{"missingfile", "the file does-not-exist.nix does not exist", "", "imports", ""},
		{"novalue", "No device specified for mount point ‘/data’.", "", "", ""},
		{"tzspace", "time.timeZone has a value of the wrong kind", "tzspace.nix:4", "nixtui set time.timeZone", "text without spaces"},
		{"dupattr", "time.timeZone is set twice in the same file", "dupattr.nix:4 and line 5", "remove one", ""},
		{"buildfail", "building my-tool failed (exit code 2)", "", "nix-store -l", "missing header foo.h"},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(td, c.file+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			// point the sample at the real test files so line numbers resolve
			text := strings.ReplaceAll(string(raw), "/cfg/", td+"/")
			d := Explain(text, td, hints)
			out := d.String()
			if !strings.Contains(d.Title, c.title) {
				t.Errorf("title %q does not contain %q", d.Title, c.title)
			}
			if c.where != "" && !strings.Contains(d.Where, c.where) {
				t.Errorf("where %q does not contain %q", d.Where, c.where)
			}
			if c.fix != "" && !strings.Contains(d.Fix, c.fix) {
				t.Errorf("fix %q does not contain %q", d.Fix, c.fix)
			}
			if c.text != "" && !strings.Contains(out, c.text) {
				t.Errorf("diagnosis does not mention %q:\n%s", c.text, out)
			}
			if testing.Verbose() {
				t.Log("\n" + out)
			}
		})
	}
}
