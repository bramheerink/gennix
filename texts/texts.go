// Package texts holds the words gennix shows people: the plain-language
// explanations of NixOS options and the help in the TUI's detail panel. They
// are Markdown files, one per text, in a folder per language
// (texts/en/options, texts/en/ui, texts/nl/…), so anyone can improve or
// translate one with a small pull request and no Go. English is complete;
// another language may hold only some texts, the rest falls back to English.
// See README.md for the format.
package texts

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"sync"
)

//go:embed */options/*.md */ui/*.md
var files embed.FS

// Base is the language every text exists in.
const Base = "en"

// Doc is one text: its front matter (key: value lines between --- lines at
// the top) and its Markdown body.
type Doc struct {
	File string
	Lang string
	Meta map[string]string
	Body string
}

// Parse reads a text file. The front matter is optional; keys are simple
// words and values one line (a list is written comma-separated).
func Parse(file string, b []byte) (Doc, error) {
	d := Doc{File: file, Meta: map[string]string{}}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	if rest, ok := strings.CutPrefix(s, "---\n"); ok {
		head, body, ok := strings.Cut(rest, "\n---\n")
		if !ok {
			return d, fmt.Errorf("%s: the front matter has no closing ---", file)
		}
		for i, l := range strings.Split(head, "\n") {
			if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "#") {
				continue
			}
			k, v, ok := strings.Cut(l, ":")
			if !ok || strings.TrimSpace(k) == "" {
				return d, fmt.Errorf("%s:%d: want \"key: value\", got %q", file, i+2, l)
			}
			d.Meta[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		s = body
	}
	d.Body = strings.TrimSpace(s)
	if d.Body == "" {
		return d, fmt.Errorf("%s: no text", file)
	}
	return d, nil
}

// List splits a comma-separated front matter value.
func (d Doc) List(key string) []string {
	var out []string
	for _, v := range strings.Split(d.Meta[key], ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// CodeBlock takes the first fenced code block in a language (```nix) out of
// the body: the code, and the body without it.
func (d Doc) CodeBlock(lang string) (code, rest string) {
	open := "```" + lang + "\n"
	i := strings.Index(d.Body, open)
	if i < 0 {
		return "", d.Body
	}
	j := strings.Index(d.Body[i+len(open):], "```")
	if j < 0 {
		return "", d.Body
	}
	code = strings.TrimSpace(d.Body[i+len(open) : i+len(open)+j])
	rest = strings.TrimSpace(d.Body[:i] + d.Body[i+len(open)+j+3:])
	return code, rest
}

var (
	once  sync.Once
	byKey map[string]Doc // "en/ui/add-user" -> text
	langs map[string]bool
	errs  []error
	lang  string
)

func load() {
	once.Do(func() {
		byKey, langs = map[string]Doc{}, map[string]bool{}
		fs.WalkDir(files, ".", func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".md") {
				return err
			}
			b, _ := files.ReadFile(p)
			d, err := Parse(p, b)
			if err != nil {
				errs = append(errs, err)
				return nil
			}
			d.Lang = strings.SplitN(p, "/", 2)[0]
			langs[d.Lang] = true
			byKey[strings.TrimSuffix(p, ".md")] = d
			return nil
		})
		lang = pickLang(os.Getenv("GENNIX_LANG"), os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
	})
}

// pickLang: the first setting that names a language gennix has texts in
// ("nl_NL.UTF-8" -> nl), else English.
func pickLang(settings ...string) string {
	for _, s := range settings {
		l := strings.ToLower(s)
		if i := strings.IndexAny(l, "_.@-"); i > 0 {
			l = l[:i]
		}
		if langs[l] {
			return l
		}
	}
	return Base
}

// Lang is the language texts are shown in.
func Lang() string { load(); return lang }

// Langs lists the languages there are texts in.
func Langs() []string {
	load()
	var out []string
	for l := range langs {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

// In: the texts of one language and kind ("en", "options"), by file.
func In(language, kind string) []Doc {
	load()
	var out []Doc
	for k, d := range byKey {
		if strings.HasPrefix(k, language+"/"+kind+"/") {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

// Options: the explanations of options in the chosen language, English where
// it has none; each names its option in the front matter key "option".
func Options() []Doc {
	load()
	byOpt := map[string]Doc{}
	for _, l := range []string{Base, lang} {
		for _, d := range In(l, "options") {
			byOpt[d.Meta["option"]] = d
		}
	}
	out := make([]Doc, 0, len(byOpt))
	for _, d := range byOpt {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

// Errors: files that could not be read (the tests fail on them; gennix
// leaves them out).
func Errors() []error { load(); return errs }

// UI is the help text <lang>/ui/<key>.md (English if not translated): its
// title (front matter "title") and Markdown body, with {placeholders} filled
// in from pairs ("app", "Firefox"). A missing text gives "", "" (a test
// checks that every key the TUI asks for exists).
func UI(key string, pairs ...string) (title, body string) {
	load()
	d, ok := byKey[lang+"/ui/"+key]
	if !ok {
		d, ok = byKey[Base+"/ui/"+key]
	}
	if !ok {
		return "", ""
	}
	r := make([]string, len(pairs))
	for i, p := range pairs {
		if i%2 == 0 {
			p = "{" + p + "}"
		}
		r[i] = p
	}
	rep := strings.NewReplacer(r...)
	return rep.Replace(d.Meta["title"]), rep.Replace(d.Body)
}

// HasUI says whether the English text ui/<key>.md exists.
func HasUI(key string) bool { load(); _, ok := byKey[Base+"/ui/"+key]; return ok }
