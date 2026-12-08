package optindex

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gennix/texts"
)

// Explanation is a plain-language paragraph about an option, for people who
// are new to NixOS. The official description is written for developers; this
// says what the option is for, when you would change it and what can go
// wrong.
type Explanation struct {
	Text    string   `json:"text"`
	Example string   `json:"example"`
	Related []string `json:"related"`
	// Rank is how common the option is in real configurations (higher: more
	// common); it orders suggestions.
	Rank int `json:"rank,omitempty"`
	// Written is true for hand-written (and fact-checked) explanations, false
	// for the automatic summary every other option gets.
	Written bool `json:"-"`
}

// The hand-written explanations live in texts/<lang>/options/*.md, one
// Markdown file per option (see texts/README.md): for the options people
// actually use (ranked with tools/optfreq over real configurations, plus the
// NixOS installer template and common newcomer needs).

var (
	explainOnce sync.Once
	explained   map[string]Explanation
)

func written() map[string]Explanation {
	explainOnce.Do(func() {
		explained = map[string]Explanation{}
		for _, d := range texts.Options() {
			name := d.Meta["option"]
			if name == "" {
				continue
			}
			example, text := d.CodeBlock("nix")
			rank, _ := strconv.Atoi(d.Meta["rank"])
			explained[name] = Explanation{Text: text, Example: example, Related: d.List("related"), Rank: rank}
		}
	})
	return explained
}

// Explain returns the explanation for o: the hand-written one when there is
// one, else an automatic summary built from what the catalogue knows.
func (o Option) Explain() Explanation {
	if e, ok := written()[o.Name]; ok {
		e.Written = true
		return e
	}
	return Explanation{Text: o.autoText()}
}

// WrittenCount is the number of hand-written explanations (for status lines).
func WrittenCount() int { return len(written()) }

var (
	reWhether = regexp.MustCompile(`^Whether to (enable|use|run|start|install|allow|create|add|build|include|load|make|set|show|generate|configure) `)
	reLinks   = regexp.MustCompile(`<(https?://[^>]+)>`)
	reMdLink  = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
)

// firstSentence is the first sentence of the official description, made a
// little friendlier ("Whether to enable X." -> "Turns on X.").
func (o Option) firstSentence() string {
	d := strings.Join(strings.Fields(o.Desc), " ")
	d = reMdLink.ReplaceAllString(d, "$1")
	d = reLinks.ReplaceAllString(d, "$1")
	if i := strings.Index(d, ". "); i > 0 {
		d = d[:i+1]
	}
	if m := reWhether.FindStringSubmatch(d); m != nil {
		verb := map[string]string{"enable": "Turns on", "use": "Uses", "run": "Runs", "start": "Starts", "install": "Installs",
			"allow": "Allows", "create": "Creates", "add": "Adds", "build": "Builds", "include": "Includes", "load": "Loads",
			"make": "Makes", "set": "Sets", "show": "Shows", "generate": "Generates", "configure": "Configures"}[m[1]]
		d = verb + " " + strings.TrimPrefix(d, m[0])
	}
	if d != "" && !strings.HasSuffix(d, ".") {
		d += "."
	}
	return d
}

// PlainType describes a NixOS type in everyday words.
func PlainType(t string) string {
	switch {
	case strings.HasPrefix(t, "null or "):
		return PlainType(strings.TrimPrefix(t, "null or ")) + ", or nothing (null)"
	case t == "boolean":
		return "on or off (true or false)"
	case strings.HasPrefix(t, "one of "):
		return "one of a fixed set of choices (" + strings.TrimPrefix(t, "one of ") + ")"
	case strings.HasSuffix(t, "without spaces"):
		return "a text without spaces"
	case strings.HasPrefix(t, "attribute set of") || strings.HasPrefix(t, "lazy attribute set of") || strings.Contains(t, "submodule") || t == "nixpkgs config":
		return "a group of named settings"
	case strings.HasPrefix(t, "string") || t == "non-empty string" || strings.HasPrefix(t, "strings concatenated"):
		return "a text"
	case strings.Contains(t, "path"):
		return "a file or folder path"
	case t == "package":
		return "a package (a program from nixpkgs)"
	case strings.Contains(t, "integer"):
		return "a whole number"
	case strings.HasPrefix(t, "list of package"):
		return "a list of programs from nixpkgs"
	case strings.HasPrefix(t, "list of "):
		return "a list"
	}
	return t
}

// autoText is the automatic summary for options without a written one.
func (o Option) autoText() string {
	var b strings.Builder
	if s := o.firstSentence(); s != "" {
		b.WriteString(s + " ")
	}
	fmt.Fprintf(&b, "The value is %s", PlainType(o.Type))
	switch d := strings.TrimSpace(o.Default); {
	case d == "":
		b.WriteString(".")
	case d == "false" && o.Type == "boolean":
		b.WriteString("; it is off unless you turn it on.")
	case d == "true" && o.Type == "boolean":
		b.WriteString("; it is on unless you turn it off.")
	case len(d) <= 40 && !strings.Contains(d, "\n"):
		fmt.Fprintf(&b, "; left alone it is `%s`.", d)
	default:
		b.WriteString("; left alone NixOS picks a sensible default.")
	}
	if o.Advanced() {
		b.WriteString(" This is an Advanced setting: " + o.AdvancedWhy() + ", so try a change in a VM first.")
	}
	b.WriteString(" (Automatic summary; the official description is below.)")
	return b.String()
}

// WrittenNames lists the options with a hand-written explanation, the most
// commonly used first.
func WrittenNames() []string {
	ex := written()
	names := make([]string, 0, len(ex))
	for n := range ex {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if ex[names[i]].Rank != ex[names[j]].Rank {
			return ex[names[i]].Rank > ex[names[j]].Rank
		}
		return names[i] < names[j]
	})
	return names
}
