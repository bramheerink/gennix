package texts

import (
	"regexp"
	"strings"
	"testing"
)

// TestTexts: every text file can be read, and its front matter fits its kind.
func TestTexts(t *testing.T) {
	for _, err := range Errors() {
		t.Error(err)
	}
	if len(In(Base, "options")) < 300 || len(In(Base, "ui")) < 10 {
		t.Fatalf("texts missing: %d options, %d ui", len(In(Base, "options")), len(In(Base, "ui")))
	}
	for _, l := range Langs() {
		seen := map[string]string{}
		for _, d := range In(l, "options") {
			o := d.Meta["option"]
			if o == "" {
				t.Errorf("%s: no \"option:\" in the front matter", d.File)
			} else if prev, ok := seen[o]; ok {
				t.Errorf("%s and %s both explain %s", prev, d.File, o)
			}
			seen[o] = d.File
			if code, _ := d.CodeBlock("nix"); code == "" {
				t.Errorf("%s: no ```nix example", d.File)
			}
		}
		for _, d := range In(l, "ui") {
			if l != Base && !HasUI(strings.TrimSuffix(strings.TrimPrefix(d.File, l+"/ui/"), ".md")) {
				t.Errorf("%s: a translation of a text that does not exist in English", d.File)
			}
		}
	}
	// every link into gennix names a real kind of target
	re := regexp.MustCompile(`\]\(([a-z]+):`)
	for _, l := range Langs() {
		for _, kind := range []string{"options", "ui"} {
			for _, d := range In(l, kind) {
				for _, m := range re.FindAllStringSubmatch(d.Body, -1) {
					if m[1] != "option" && m[1] != "pkg" && m[1] != "https" && m[1] != "http" {
						t.Errorf("%s: unknown link kind %q (option:, pkg: or https:)", d.File, m[1])
					}
				}
			}
		}
	}
}

func TestParse(t *testing.T) {
	d, err := Parse("x.md", []byte("---\noption: a.b\nrelated: c, d\n---\n\nText `x`.\n\n```nix\na.b = 1;\n```\n"))
	if err != nil {
		t.Fatal(err)
	}
	code, rest := d.CodeBlock("nix")
	if d.Meta["option"] != "a.b" || strings.Join(d.List("related"), "|") != "c|d" || code != "a.b = 1;" || rest != "Text `x`." {
		t.Errorf("%+v %q %q", d, code, rest)
	}
	if _, err := Parse("y.md", []byte("---\noption a\n---\nx")); err == nil {
		t.Error("a broken front matter line must be an error")
	}
	if _, err := Parse("z.md", []byte("---\noption: a\n")); err == nil {
		t.Error("an unclosed front matter must be an error")
	}
	if pickLang("nl_NL.UTF-8") != Base && !langs["nl"] {
		t.Error("an unknown language must fall back to English")
	}
}
