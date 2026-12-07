// catalog builds gennix's software catalogue overlay: per program a
// popularity score, kind, group and search keywords. It is a maintainer tool
// with its own Go module, so gennix itself never contains AI code and no
// gennix user ever triggers an AI call; users only get the overlay file.
//
//	go run . fetch  [-data DIR] [-channel nixos-26.11]   download the public sources
//	go run . build  [-data DIR]                          write the overlay + todo.jsonl
//	go run . label  -in todo.jsonl                       label new programs (Claude Haiku, your key)
//	go run . choices                                     refresh shipped value lists (glibc locales)
//
// A refresh is: fetch, build, label (only programs without a label: a few
// cents), build again, then run gennix's tests (TestRanking) before
// committing internal/pkgindex/overlay.tsv.gz and data/labels.json.
// The API key is read from ~/.config/gennix/anthropic-key (or ANTHROPIC_API_KEY).
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"strings"
	"sync"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Prices of claude-haiku-5-5 per million tokens (prompts under 100K tokens).
const (
	model       = "claude-haiku-5-5"
	pricePerMIn = 0.10
	pricePerMOu = 0.50
)

var groups = []string{"Internet & Browsers", "Chat & Communication", "Mail", "Office & Writing", "Graphics & Photos",
	"Music & Audio", "Video", "Games", "Development", "Terminal tools", "System & Hardware", "Security & Privacy",
	"Files & Sync", "Science & Education", "Fonts & Themes", "Desktop", "Servers & Services"}

var kinds = []string{"app", "tui", "cli", "service", "lib", "base", "font", "theme"}

const instructions = `You label software packages for a software catalogue that Linux (NixOS) newcomers browse like an app store.

For each package you get its nixpkgs attribute, package name and description (often terse, e.g. "GNU Image Manipulation Program"). Decide from your own knowledge of the software; the description is only a hint.

Return one JSON object, mapping every attribute to:
  "kind": one of app (desktop application with a window), tui (full-screen terminal application), cli (command-line tool), service (background daemon or server), lib (mainly a library or SDK), base (core OS plumbing a desktop user never picks), font, theme (icons, themes, cursors)
  "group": one of ` + `"Internet & Browsers", "Chat & Communication", "Mail", "Office & Writing", "Graphics & Photos", "Music & Audio", "Video", "Games", "Development", "Terminal tools", "System & Hardware", "Security & Privacy", "Files & Sync", "Science & Education", "Fonts & Themes", "Desktop", "Servers & Services"` + `
     Use "Terminal tools" for general-purpose cli/tui utilities that fit no topic (ripgrep, fzf, jq); a topical tool goes to its topic (ffmpeg and yt-dlp: Video, git: Development).
  "keywords": 3 to 8 lowercase phrases a newcomer would type to find it, with synonyms and what it replaces (gimp: "image editor", "photo editing", "paint", "photoshop alternative"; vlc: "video player", "media player", "dvd", "music player"). Do not repeat the name.
  "blurb": a plain description of at most 12 words ("Free image editor for retouching photos and painting").
  "unsure": true, only if you do not know the software and guessed from its name and description.

Reply with the JSON object only, no other text.`

type item struct {
	Attr        string `json:"attr"`
	Pname       string `json:"pname"`
	Description string `json:"description"`
}

type label struct {
	Kind     string   `json:"kind"`
	Group    string   `json:"group"`
	Keywords []string `json:"keywords"`
	Blurb    string   `json:"blurb"`
	Unsure   bool     `json:"unsure,omitempty"`
}

func (l label) check() error {
	switch {
	case !contains(kinds, l.Kind):
		return fmt.Errorf("kind %q", l.Kind)
	case !contains(groups, l.Group):
		return fmt.Errorf("group %q", l.Group)
	case len(l.Keywords) < 2 || len(l.Keywords) > 10:
		return fmt.Errorf("%d keywords", len(l.Keywords))
	case l.Blurb == "" || len(strings.Fields(l.Blurb)) > 16:
		return fmt.Errorf("blurb %q", l.Blurb)
	}
	return nil
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

const (
	defaultData    = "data/sources"
	defaultLabels  = "data/labels.json"
	defaultOverlay = "../../internal/pkgindex/overlay.tsv.gz"
	defaultTodo    = "data/todo.jsonl"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: catalog fetch|build|label  (see the package comment)")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "fetch":
		fs := flag.NewFlagSet("fetch", flag.ExitOnError)
		data := fs.String("data", defaultData, "where the sources go")
		channel := fs.String("channel", "nixos-26.11", "NixOS channel of the package list")
		fs.Parse(os.Args[2:])
		exitOn(fetch(*data, *channel))
		return
	case "build":
		fs := flag.NewFlagSet("build", flag.ExitOnError)
		data := fs.String("data", defaultData, "the fetched sources")
		labels := fs.String("labels", defaultLabels, "labels JSON")
		out := fs.String("out", defaultOverlay, "overlay to write")
		todo := fs.String("todo", defaultTodo, "popular programs without a label")
		fs.Parse(os.Args[2:])
		exitOn(build(*data, *labels, *out, *todo))
		return
	case "choices":
		// lists gennix ships because the system holds them only in part
		exitOn(refreshChoices("../../internal/optindex/choices"))
		return
	case "label":
	default:
		fmt.Fprintln(os.Stderr, "usage: catalog fetch|build|label")
		os.Exit(2)
	}
	fs := flag.NewFlagSet("label", flag.ExitOnError)
	in := fs.String("in", defaultTodo, "items, one JSON object per line: {attr, pname, description}")
	out := fs.String("out", defaultLabels, "labels JSON (existing labels are kept and not asked again)")
	per := fs.Int("per", 50, "items per request")
	parallel := fs.Int("parallel", 4, "requests at the same time")
	fs.Parse(os.Args[2:])
	// a few rounds: what failed (a malformed answer) is asked again
	for round := 1; round <= 3; round++ {
		left, err := run(*in, *out, *per, *parallel)
		if err != nil {
			fmt.Fprintln(os.Stderr, "catalog:", err)
			os.Exit(1)
		}
		if left == 0 {
			return
		}
	}
}

func exitOn(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
}

func apiKey() (string, error) {
	if k := os.Getenv("ANTHROPIC_API_KEY"); k != "" {
		return k, nil
	}
	home, _ := os.UserHomeDir()
	b, err := os.ReadFile(filepath.Join(home, ".config", "gennix", "anthropic-key"))
	if err != nil {
		return "", errors.New("no API key: put it in ~/.config/gennix/anthropic-key or ANTHROPIC_API_KEY")
	}
	return strings.TrimSpace(string(b)), nil
}

func run(in, out string, per, parallel int) (left int, err error) {
	items, err := readItems(in)
	if err != nil {
		return 0, err
	}
	labels := map[string]label{}
	if b, err := os.ReadFile(out); err == nil {
		json.Unmarshal(b, &labels)
	}
	var todo []item
	for _, it := range items {
		if _, done := labels[it.Attr]; !done {
			todo = append(todo, it)
		}
	}
	fmt.Fprintf(os.Stderr, "%d items, %d already labelled, %d to do\n", len(items), len(items)-len(todo), len(todo))
	if len(todo) == 0 {
		return 0, nil
	}
	key, err := apiKey()
	if err != nil {
		return 0, err
	}
	client := anthropic.NewClient(option.WithAPIKey(key))

	var (
		mu       sync.Mutex
		tokIn    int64
		tokOut   int64
		failures []string
		wg       sync.WaitGroup
		sem      = make(chan struct{}, parallel)
	)
	ask := func(chunk []item) {
		defer wg.Done()
		sem <- struct{}{}
		defer func() { <-sem }()
		got, usage, err := labelChunk(context.Background(), client, chunk)
		mu.Lock()
		defer mu.Unlock()
		tokIn += usage.InputTokens
		tokOut += usage.OutputTokens
		if err != nil {
			failures = append(failures, err.Error())
			return
		}
		for _, it := range chunk {
			l, ok := got[it.Attr]
			if !ok {
				failures = append(failures, it.Attr+": missing in the answer")
				continue
			}
			if err := l.check(); err != nil {
				failures = append(failures, it.Attr+": "+err.Error())
				continue
			}
			labels[it.Attr] = l
		}
	}
	for i := 0; i < len(todo); i += per {
		wg.Add(1)
		go ask(todo[i:min(i+per, len(todo))])
	}
	wg.Wait()

	// encoding/json writes map keys sorted, so diffs between runs stay small
	b, _ := json.MarshalIndent(labels, "", " ")
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return 0, err
	}
	cost := float64(tokIn)/1e6*pricePerMIn + float64(tokOut)/1e6*pricePerMOu
	fmt.Fprintf(os.Stderr, "labelled %d; %d problems; %d input + %d output tokens ≈ $%.4f\n", len(labels), len(failures), tokIn, tokOut, cost)
	for i, f := range failures {
		if i == 10 {
			fmt.Fprintf(os.Stderr, "  … %d more\n", len(failures)-10)
			break
		}
		fmt.Fprintln(os.Stderr, "  "+f)
	}
	for _, it := range todo {
		if _, ok := labels[it.Attr]; !ok {
			left++
		}
	}
	return left, nil
}

func labelChunk(ctx context.Context, client anthropic.Client, chunk []item) (map[string]label, anthropic.Usage, error) {
	var lines []string
	for _, it := range chunk {
		b, _ := json.Marshal(it)
		lines = append(lines, string(b))
	}
	resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:        model,
		MaxTokens:    16000,
		System:       []anthropic.TextBlockParam{{Text: instructions, CacheControl: anthropic.NewCacheControlEphemeralParam()}},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortLow},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(strings.Join(lines, "\n"))),
		},
	})
	if err != nil {
		return nil, anthropic.Usage{}, err
	}
	if resp.StopReason == anthropic.StopReasonRefusal {
		return nil, resp.Usage, fmt.Errorf("refused (%s)", resp.StopDetails.Category)
	}
	var text strings.Builder
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	s := strings.TrimSpace(text.String())
	s = strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(s, "```json"), "```"), "```")
	got, err := parseLabels(strings.TrimSpace(s))
	if err != nil {
		return nil, resp.Usage, fmt.Errorf("answer is not JSON (%v): %.80s", err, s)
	}
	return got, resp.Usage, nil
}

// parseLabels accepts the asked-for object (attr -> label) and the list form
// small models sometimes return instead ([{attr, kind, …}, …]).
func parseLabels(s string) (map[string]label, error) {
	var got map[string]label
	if err := json.Unmarshal([]byte(s), &got); err == nil {
		return got, nil
	}
	var list []struct {
		Attr string `json:"attr"`
		label
	}
	if err := json.Unmarshal([]byte(s), &list); err != nil {
		return nil, err
	}
	got = map[string]label{}
	for _, l := range list {
		if l.Attr != "" && l.Kind != "" {
			got[l.Attr] = l.label
		}
	}
	return got, nil
}

func readItems(path string) ([]item, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var items []item
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var it item
		if json.Unmarshal(sc.Bytes(), &it) == nil && it.Attr != "" {
			items = append(items, it)
		}
	}
	return items, sc.Err()
}
