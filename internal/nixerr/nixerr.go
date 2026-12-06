// Package nixerr turns Nix error output into a diagnosis in plain language:
// what is wrong, where (file:line), and how to fix it, preferably as a nixtui
// command. The full Nix output stays available for whoever wants it.
//
// The patterns match the messages of Nix 2.35 / nixpkgs 26.11; see testdata/
// for the real outputs they were written against.
package nixerr

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"nixtui/internal/nixsrc"
)

// Diagnosis is an explained error.
type Diagnosis struct {
	Title  string // what is wrong, in one line
	Where  string // file:line, relative to the configuration when possible
	Detail string // a few more lines of context
	Fix    string // how to fix it
	Raw    string // the full Nix output
}

func (d *Diagnosis) String() string {
	var b strings.Builder
	b.WriteString("✗ " + d.Title + "\n")
	if d.Where != "" {
		b.WriteString("  where: " + d.Where + "\n")
	}
	if d.Detail != "" {
		b.WriteString("  " + strings.ReplaceAll(strings.TrimSpace(d.Detail), "\n", "\n  ") + "\n")
	}
	if d.Fix != "" {
		b.WriteString("  fix:   " + strings.ReplaceAll(d.Fix, "\n", "\n         ") + "\n")
	}
	return b.String()
}

// Hints lets the caller look things up in its catalogues.
type Hints struct {
	SuggestOption  func(name string) []string       // similar option names
	SuggestPackage func(name string) []string       // similar package names
	Deprecated     func(name string) (string, bool) // explanation for an outdated option
}

var (
	ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

	reType       = regexp.MustCompile("A definition for option `([^']+)' is not of type `([^']+)'\\.(?: TypeError:)? Definition values:\\s*- In `([^']+)': (.*)")
	reNotExist   = regexp.MustCompile("The option `([^']+)' does not exist\\. Definition values:\\s*- In `([^']+)'")
	reConflict   = regexp.MustCompile("The option `([^']+)' has conflicting definition values:")
	reUnique     = regexp.MustCompile("The option `([^']+)' is defined multiple times while it's expected to be unique")
	reDefLine    = regexp.MustCompile("^- In `([^']+)'(?::\\s*(.*))?$")
	reUndefVar   = regexp.MustCompile(`undefined variable '([^']+)'\s+at (\S+?):(\d+):(\d+):`)
	reAttrMiss   = regexp.MustCompile(`attribute '([^']+)' missing\s+at (\S+?):(\d+):(\d+):`)
	reSyntax     = regexp.MustCompile(`syntax error, ([^\n]+)\s+at (\S+?):(\d+):(\d+):`)
	reAssertions = regexp.MustCompile(`(?s)Failed assertions:\n(.*)`)
	reRemoved    = regexp.MustCompile("The option definition `([^']+)' in `([^']+)' no longer has any effect; please remove it\\.\\s*(.*)")
	reRefuse     = regexp.MustCompile(`Refusing to evaluate package '([^']+)' in \S+ because (it has an unfree license|it has been marked as insecure|it is marked as broken|it is not available on the requested hostPlatform)?`)
	reRecursion  = regexp.MustCompile(`infinite recursion encountered`)
	reEvalOption = regexp.MustCompile("while evaluating the option `([^']+)'")
	reDupAttr    = regexp.MustCompile(`attribute '([^']+)' already defined at (\S+?):(\d+):\d+\s+at \S+?:(\d+):\d+:`)
	reMissing    = regexp.MustCompile(`path '([^']+)' does not exist`)
	reNoValue    = regexp.MustCompile("The option `([^']+)' was accessed but has no value defined")
	reBuild      = regexp.MustCompile(`Cannot build '(/nix/store/[^']+)'\.\s*Reason: builder failed with exit code (\d+)`)
	reLastLog    = regexp.MustCompile(`(?s)Last \d+ log lines:\n(.*?)\n\s*For full logs, run`)
	reStoreName  = regexp.MustCompile(`^/nix/store/[a-z0-9]{32}-(.*?)(\.drv)?$`)
)

// clean strips colors and the indentation Nix adds to every line.
func clean(raw string) string {
	lines := strings.Split(ansiRe.ReplaceAllString(raw, ""), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Join(lines, "\n")
}

// Explain diagnoses Nix output. dir is the configuration directory (for
// relative locations and line numbers). It always returns a diagnosis; for
// unknown errors it is the last error message.
func Explain(raw, dir string, h Hints) *Diagnosis {
	t := clean(raw)
	d := explain(t, dir, h)
	d.Raw = raw
	return d
}

func explain(t, dir string, h Hints) *Diagnosis {
	rel := func(f string) string {
		if dir != "" {
			if r, err := filepath.Rel(dir, f); err == nil && !strings.HasPrefix(r, "..") {
				return r
			}
		}
		if i := strings.Index(f, "/nixos/modules/"); i >= 0 {
			return "NixOS module " + f[i+len("/nixos/modules/"):]
		}
		return f
	}
	where := func(file, option string) string {
		if line := lineOf(file, option); line > 0 {
			return fmt.Sprintf("%s:%d", rel(file), line)
		}
		return rel(file)
	}

	// Build failures first: the evaluation succeeded, a package did not build.
	if m := reBuild.FindStringSubmatch(t); m != nil {
		name := m[1]
		if s := reStoreName.FindStringSubmatch(m[1]); s != nil {
			name = s[1]
		}
		detail := ""
		if l := reLastLog.FindStringSubmatch(t); l != nil {
			detail = "Last lines of its build log:\n" + strings.TrimSpace(l[1])
		}
		return &Diagnosis{
			Title:  fmt.Sprintf("building %s failed (exit code %s)", name, m[2]),
			Detail: detail,
			Fix: fmt.Sprintf("this package does not build here. If you added it, remove it (nixtui pkg rm …) or pick another one.\n"+
				"Full build log: nix-store -l %s", m[1]),
		}
	}

	if m := reType.FindStringSubmatch(t); m != nil {
		opt, typ, file, val := m[1], m[2], m[3], strings.TrimSpace(m[4])
		return &Diagnosis{
			Title:  fmt.Sprintf("%s has a value of the wrong kind", opt),
			Where:  where(file, opt),
			Detail: fmt.Sprintf("It is %s, but it must be %s.", val, describeType(typ)),
			Fix:    fmt.Sprintf("nixtui set %s <value>   (see: nixtui option info %s)", opt, opt),
		}
	}

	if m := reRemoved.FindStringSubmatch(t); m != nil {
		return &Diagnosis{
			Title:  fmt.Sprintf("%s no longer exists in this NixOS version", m[1]),
			Where:  where(m[2], m[1]),
			Detail: firstLine(m[3]),
			Fix:    fmt.Sprintf("nixtui unset %s", m[1]),
		}
	}

	if m := reNotExist.FindStringSubmatch(t); m != nil {
		opt, file := m[1], m[2]
		d := &Diagnosis{Title: fmt.Sprintf("%s is not a NixOS option", opt), Where: where(file, opt)}
		if h.Deprecated != nil {
			if why, ok := h.Deprecated(opt); ok {
				d.Fix = why
				return d
			}
		}
		if h.SuggestOption != nil {
			if s := h.SuggestOption(opt); len(s) > 0 {
				d.Detail = "Did you mean " + strings.Join(s, " or ") + "?"
			}
		}
		d.Fix = "check the spelling, or search: nixtui option search " + lastSeg(opt)
		return d
	}

	if m := reConflict.FindStringSubmatch(t); m != nil {
		defs := definitions(t, m[0])
		var lines []string
		for _, df := range defs {
			lines = append(lines, fmt.Sprintf("%s sets %s", where(df[0], m[1]), df[1]))
		}
		return &Diagnosis{
			Title:  fmt.Sprintf("%s is set to different values in different places", m[1]),
			Detail: strings.Join(lines, "\n"),
			Fix:    "keep one of them: remove the other (nixtui unset in that configuration, or edit that file), or make one win (Advanced: lib.mkForce)",
		}
	}

	if m := reUnique.FindStringSubmatch(t); m != nil {
		defs := definitions(t, m[0])
		var files []string
		for _, df := range defs {
			files = append(files, where(df[0], m[1]))
		}
		return &Diagnosis{
			Title:  fmt.Sprintf("%s may only be set once, but is set in several places", m[1]),
			Detail: "Set in: " + strings.Join(files, ", "),
			Fix:    "remove all but one of them",
		}
	}

	if m := reDupAttr.FindStringSubmatch(t); m != nil {
		return &Diagnosis{
			Title:  fmt.Sprintf("%s is set twice in the same file", m[1]),
			Where:  fmt.Sprintf("%s:%s and line %s", rel(m[2]), m[3], m[4]),
			Detail: "Nix does not allow setting the same thing twice in one block.",
			Fix:    "remove one of the two lines",
		}
	}
	if m := reUndefVar.FindStringSubmatch(t); m != nil {
		return unknownName(m[1], m[2], m[3], rel, h)
	}
	if m := reAttrMiss.FindStringSubmatch(t); m != nil {
		return unknownName(m[1], m[2], m[3], rel, h)
	}

	if m := reSyntax.FindStringSubmatch(t); m != nil {
		d := &Diagnosis{
			Title:  "the file is not valid Nix: " + m[1],
			Where:  fmt.Sprintf("%s:%s", rel(m[2]), m[3]),
			Detail: sourceLines(m[2], m[3]),
		}
		if strings.Contains(m[1], "expecting ';'") {
			d.Fix = "a ';' is probably missing at the end of the line before"
		} else {
			d.Fix = "fix the file by hand at that line (nixtui only edits valid files)"
		}
		return d
	}

	if m := reRefuse.FindStringSubmatch(t); m != nil {
		switch {
		case strings.Contains(m[2], "unfree"):
			return &Diagnosis{
				Title:  fmt.Sprintf("%s is not free software, and unfree software is not allowed yet", m[1]),
				Detail: "NixOS refuses packages with an unfree license unless you allow them.",
				Fix:    "nixtui set nixpkgs.config.allowUnfree true",
			}
		case strings.Contains(m[2], "insecure"):
			return &Diagnosis{
				Title: fmt.Sprintf("%s is marked as insecure", m[1]),
				Fix:   "remove it, or (Advanced) allow it explicitly with nixpkgs.config.permittedInsecurePackages",
			}
		case strings.Contains(m[2], "broken"):
			return &Diagnosis{Title: fmt.Sprintf("%s is marked as broken in this NixOS version", m[1]), Fix: "remove it or use an alternative"}
		case strings.Contains(m[2], "hostPlatform"):
			return &Diagnosis{Title: fmt.Sprintf("%s is not available for this kind of computer", m[1]), Fix: "remove it or use an alternative"}
		}
	}

	if reRecursion.MatchString(t) {
		d := &Diagnosis{Title: "a setting depends on itself (infinite recursion)"}
		var opt string
		for _, m := range reEvalOption.FindAllStringSubmatch(t, -1) {
			if !strings.Contains(m[1], "${") { // skip quoted Nix source in the trace
				opt = m[1]
			}
		}
		if opt != "" {
			d.Title = fmt.Sprintf("%s depends on itself (infinite recursion)", opt)
			d.Fix = fmt.Sprintf("look for a value that uses config.%s to define %s", opt, opt)
		}
		return d
	}

	if m := reMissing.FindStringSubmatch(t); m != nil {
		return &Diagnosis{
			Title: fmt.Sprintf("the file %s does not exist", rel(m[1])),
			Fix:   "fix or remove the reference to it (often in imports)",
		}
	}

	if m := reNoValue.FindStringSubmatch(t); m != nil {
		return &Diagnosis{
			Title: fmt.Sprintf("%s must be set, but has no value", m[1]),
			Fix:   fmt.Sprintf("nixtui set %s <value>   (see: nixtui option info %s)", m[1], m[1]),
		}
	}

	if m := reAssertions.FindStringSubmatch(t); m != nil {
		var items []string
		for _, l := range strings.Split(m[1], "\n") {
			if strings.HasPrefix(l, "- ") {
				items = append(items, strings.TrimPrefix(l, "- "))
			}
		}
		title := "NixOS found a problem in the configuration"
		if len(items) == 1 {
			title = items[0]
		}
		return &Diagnosis{Title: title, Detail: "- " + strings.Join(items, "\n- ")}
	}

	return &Diagnosis{Title: lastError(t)}
}

func unknownName(name, file, line string, rel func(string) string, h Hints) *Diagnosis {
	d := &Diagnosis{Where: fmt.Sprintf("%s:%s", rel(file), line), Detail: sourceLines(file, line)}
	if isPackageContext(file, line, name) {
		d.Title = fmt.Sprintf("there is no package called %s", name)
		if h.SuggestPackage != nil {
			if s := h.SuggestPackage(name); len(s) > 0 {
				d.Fix = "did you mean " + strings.Join(s, " or ") + "? (nixtui pkg search " + name + ")"
				return d
			}
		}
		d.Fix = "search for the right name: nixtui pkg search " + name
		return d
	}
	d.Title = fmt.Sprintf("%s is not defined here", name)
	d.Fix = "check the spelling at that line"
	return d
}

// definitions reads the "- In `file': value" lines that follow a message.
func definitions(t, after string) [][2]string {
	i := strings.Index(t, after)
	if i < 0 {
		return nil
	}
	var out [][2]string
	for _, l := range strings.Split(t[i+len(after):], "\n") {
		if m := reDefLine.FindStringSubmatch(l); m != nil {
			out = append(out, [2]string{m[1], m[2]})
		} else if len(out) > 0 && l != "" && !strings.HasPrefix(l, "Definition values") {
			break
		}
	}
	return out
}

// describeType turns a NixOS type description into plain words.
func describeType(t string) string {
	switch {
	case t == "boolean":
		return "true or false"
	case strings.HasPrefix(t, "one of "):
		return t
	case strings.HasSuffix(t, "without spaces"):
		return "a text without spaces (in quotes), e.g. America/New_York"
	case t == "string" || strings.HasPrefix(t, "string"):
		return "a text (in quotes)"
	case strings.Contains(t, "integer"):
		return "a whole number (" + t + ")"
	case strings.HasPrefix(t, "list of "):
		return "a list (" + t + ")"
	case strings.HasPrefix(t, "null or "):
		return "empty (null) or " + describeType(strings.TrimPrefix(t, "null or "))
	}
	return t
}

func lineOf(file, option string) int {
	f, err := nixsrc.Parse(file)
	if err != nil {
		return 0
	}
	for _, b := range f.Find(option) {
		return b.Line
	}
	return 0
}

func sourceLine(file, line string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	var n int
	fmt.Sscan(line, &n)
	lines := strings.Split(string(b), "\n")
	if n < 1 || n > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[n-1])
}

func sourceLines(file, line string) string {
	if s := sourceLine(file, line); s != "" {
		return "the line: " + s
	}
	return ""
}

// isPackageContext reports whether the unknown name sits in a package list.
func isPackageContext(file, line, name string) bool {
	s := sourceLine(file, line)
	return strings.Contains(s, "pkgs."+name) || strings.Contains(s, "with pkgs") || strings.Contains(s, "Packages")
}

func lastSeg(opt string) string {
	segs := nixsrc.SplitPath(opt)
	return segs[len(segs)-1]
}

func firstLine(s string) string { return strings.SplitN(strings.TrimSpace(s), "\n", 2)[0] }

// lastError is the fallback: the last "error:" message.
func lastError(t string) string {
	lines := strings.Split(t, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "error:") {
			msg := strings.TrimSpace(strings.TrimPrefix(lines[i], "error:"))
			if msg == "" && i+1 < len(lines) {
				msg = lines[i+1]
			}
			return msg
		}
	}
	return strings.TrimSpace(t)
}

// Distance is the edit distance (with swapped neighbours counting as one
// edit, so gti -> git is 1), for "did you mean" suggestions.
func Distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}
