package ui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/glamour"
	gansi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"gennix/internal/optindex"
	"gennix/texts"
)

// Texts are Markdown (texts/<lang>/…, written by people, not programmers);
// glamour turns them into terminal text. Each kind of mark has one meaning,
// so writers need no colors of their own:
//
//	`code`      a NixOS name, file or command   peach
//	**strong**  what matters most               blue
//	*emph*      a term, a concept               mauve
//	> quote     a warning                       yellow, with a bar
//	[a](url)    a link                          blue, underlined

var (
	mdMu    sync.Mutex
	mdCache = map[string][]string{}
	mdStyle *gansi.StyleConfig
)

func mdColors() *gansi.StyleConfig {
	if mdStyle != nil {
		return mdStyle
	}
	dark := lipgloss.HasDarkBackground()
	c := func(a lipgloss.AdaptiveColor) *string {
		v := a.Light
		if dark {
			v = a.Dark
		}
		return &v
	}
	t, zero, two := true, uint(0), uint(2)
	bar := "▌ "
	theme := codeStyle[0]
	if dark {
		theme = codeStyle[1]
	}
	mdStyle = &gansi.StyleConfig{
		Document:       gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: c(cText)}, Margin: &zero},
		Paragraph:      gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: c(cText)}},
		Text:           gansi.StylePrimitive{Color: c(cText)},
		Heading:        gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: c(cNixLight), Bold: &t, BlockSuffix: "\n"}},
		Strong:         gansi.StylePrimitive{Color: c(cNixLight), Bold: &t},
		Emph:           gansi.StylePrimitive{Color: c(cMauve), Italic: &t},
		Code:           gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: c(cPeach)}},
		CodeBlock:      gansi.StyleCodeBlock{StyleBlock: gansi.StyleBlock{Margin: &zero}, Theme: theme},
		Link:           gansi.StylePrimitive{Color: c(cNixLight), Underline: &t},
		LinkText:       gansi.StylePrimitive{Color: c(cNixLight)},
		BlockQuote:     gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: c(cYellow)}, Indent: &zero, IndentToken: &bar},
		List:           gansi.StyleList{LevelIndent: two},
		Item:           gansi.StylePrimitive{BlockPrefix: "• "},
		Enumeration:    gansi.StylePrimitive{BlockPrefix: ". "},
		HorizontalRule: gansi.StylePrimitive{Color: c(cBorder), Format: "\n────────\n"},
	}
	return mdStyle
}

// markdown renders a text to lines of at most w cells. Rendering is cached:
// the detail panel is drawn on every key press.
func markdown(src string, w int) []string {
	if w < 10 {
		w = 10
	}
	key := strconv.Itoa(w) + "\x00" + src
	mdMu.Lock()
	defer mdMu.Unlock()
	if l, ok := mdCache[key]; ok {
		return l
	}
	var lines []string
	r, err := glamour.NewTermRenderer(glamour.WithStyles(*mdColors()), glamour.WithWordWrap(w),
		glamour.WithColorProfile(lipgloss.ColorProfile()))
	out := ""
	if err == nil {
		out, err = r.Render(src)
	}
	if err != nil {
		lines = wrap(src, w) // never lose a text over its markup
	} else {
		// glamour pads every line with styled spaces to the full width; cut
		// them, so a line is only as wide as its text
		for _, l := range strings.Split(strings.Trim(out, "\n"), "\n") {
			plain := strings.TrimRight(ansi.Strip(l), " ")
			if plain == "" {
				lines = append(lines, "")
				continue
			}
			lines = append(lines, ansi.Truncate(l, ansi.StringWidth(plain), "")+"\x1b[0m")
		}
		for len(lines) > 0 && lines[0] == "" {
			lines = lines[1:]
		}
	}
	if len(mdCache) > 500 {
		clear(mdCache)
	}
	mdCache[key] = lines
	return lines
}

// Links in a text lead to other things in gennix:
//
//	[SSH](option:services.openssh.enable)   a NixOS option
//	[Firefox](pkg:firefox)                  a package
//	[nixos.org](https://nixos.org)          a web page (shown, not opened)
//
// An option or package link gets a number (¹ ² ³); alt+number, or the number
// alone where you are not typing a search, follows it. The "see also" options
// of an explanation are numbered after them.
type link struct {
	kind   string // option or pkg
	target string
	text   string
}

var reLink = regexp.MustCompile(`\[([^\]]+)\]\((option|pkg):([^)\s]+)\)`)

var superscript = []string{"⁰", "¹", "²", "³", "⁴", "⁵", "⁶", "⁷", "⁸", "⁹"}

func linkMark(n int) string {
	if n < len(superscript) {
		return superscript[n]
	}
	return "⁺"
}

// withLinks replaces the gennix links in src by their text and a number
// (counting on from len(links)), and adds them to links.
func withLinks(src string, links *[]link) string {
	return reLink.ReplaceAllStringFunc(src, func(s string) string {
		p := reLink.FindStringSubmatch(s)
		*links = append(*links, link{kind: p[2], target: p[3], text: p[1]})
		return "**" + p[1] + "**" + linkMark(len(*links))
	})
}

// entryHelp: the Markdown help of an entry (what the detail panel renders)
// and its links, numbered in the order they are shown.
func (m Model) entryHelp(e entry) (title, body string, links []link) {
	switch e.kind {
	case eOpt, eMine, eSuggest:
		ex := e.opt.Explain()
		if e.base.Name != "" {
			ex = e.base.Explain()
		}
		if !ex.Written {
			return "", "", nil
		}
		body = withLinks(ex.Text, &links)
		for _, r := range ex.Related {
			links = append(links, link{kind: "option", target: r, text: r})
		}
		return "", body, links
	case eChoice:
		if ex := (optindex.Option{Name: m.pickOpt.Name}).Explain(); ex.Written {
			return "", withLinks(ex.Text, &links), links
		}
		return "", "", nil
	}
	key, pairs := "", []string(nil)
	switch e.kind {
	case eAddItem:
		if c, ok := collectionOf(e.short); ok {
			key = c.text
		}
	case eInspectNew:
		key = "inspect"
	case eNewSystem:
		key = "new-system"
	case eNewClean:
		key = "new-clean"
	case eNewCopy:
		key, pairs = "new-copy", []string{"config", m.a.ConfigName}
	case eSoftware:
		key = "software"
	case eRegion:
		key = "region"
	case eAddIn:
		key, pairs = "add-setting", []string{"chapter", e.chap}
	case ePkgGroup, ePkgCLI, ePkgMore:
		n := 0
		if m.ix != nil {
			n = len(m.ix.Pkgs)
		}
		key, pairs = "store-group", []string{"count", fmt.Sprintf("%d", n)}
	case eAppAll:
		ap, name := m.appFor(e)
		key, pairs = "app-all", []string{"app", name, "count", fmt.Sprintf("%d", m.appSettingsCount(ap))}
	}
	if key == "" {
		return "", "", nil
	}
	title, body = texts.UI(key, pairs...)
	return title, withLinks(body, &links), links
}

// followLink goes to link n (1-based) of the selected entry's help.
func (m *Model) followLink(n int) bool {
	e, ok := m.selected()
	if !ok {
		return false
	}
	_, _, links := m.entryHelp(e)
	if n < 1 || n > len(links) {
		return false
	}
	l := links[n-1]
	switch l.kind {
	case "option":
		m.open(vSearch, nil, nil)
	case "pkg":
		m.open(vPkgs, nil, nil)
	}
	m.search.SetValue(l.target)
	m.query = l.target
	m.cursor, m.offset = 0, 0
	m.rebuild()
	for i, x := range m.entries {
		if x.opt.Name == l.target || x.pkg.Attr == l.target {
			m.cursor = i
			break
		}
	}
	return true
}

// linkKey: the link number of a key press (alt+3, or 3 where no search takes
// the digits), or 0.
func (m *Model) linkKey(key string) int {
	k, alt := strings.CutPrefix(key, "alt+")
	if len(k) != 1 || k[0] < '1' || k[0] > '9' || !alt && m.searching() {
		return 0
	}
	return int(k[0] - '0')
}
