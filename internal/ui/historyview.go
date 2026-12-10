package ui

import (
	"context"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"strconv"
	"strings"

	"gennix/internal/deploy"
	"gennix/internal/workspace"
)

// The history screen (u): nothing is undone at a key press. It lists the
// versions of your configuration (what each changed, which one runs, which
// are in the boot menu) and the NixOS generations of this machine (NixOS's
// own list: the boot menu). From there you go back, after a question that
// says what will happen.

type histRow struct {
	gen    bool
	ver    workspace.Version
	g      deploy.Generation
	gens   []deploy.Generation // for a version: the generations built from it
	first  bool                // the latest version (or generation)
	runs   bool                // a version: its files are what this machine runs (also after a restore)
	undone bool                // a version: a later version took it back (undo)
}

func (m *Model) openHistory() {
	m.open(vHistory, nil, nil)
	for i, e := range m.entries { // start on the latest version, not the state lines
		if e.kind == eHist {
			m.cursor = i
			break
		}
	}
}

func (m *Model) buildHistory() {
	m.hist = nil
	vs, _ := m.a.Versions(50)
	gens, _ := deploy.Generations()
	of := func(id string) []deploy.Generation {
		var out []deploy.Generation
		for _, g := range gens {
			if strings.HasSuffix(g.Revision, ":"+m.a.ConfigName+":"+id) || strings.HasSuffix(g.Revision, m.a.ConfigName+":"+id) {
				out = append(out, g)
			}
		}
		return out
	}
	// the state in two lines: where your files are, and what this machine runs
	running, runGen := "", 0
	var runWhen string
	for _, g := range gens {
		if g.Running {
			runGen, runWhen = g.Number, g.When.Format("2 Jan 15:04")
			if f := strings.Split(g.Revision, ":"); len(f) == 3 && f[1] == m.a.ConfigName {
				running = f[2]
			}
		}
	}
	// by content: a restore of the running version runs too
	runs := func(v workspace.Version) bool { return false }
	for _, v := range vs {
		if v.ID == running && v.Content != "" {
			c := v.Content
			runs = func(w workspace.Version) bool { return w.Content == c }
		}
	}
	if len(vs) > 0 {
		files := vs[0].ID + "  (" + vs[0].When.Format("2 Jan 15:04") + ")"
		if runs(vs[0]) {
			files += " · this runs"
		} else {
			files += " · not deployed"
		}
		m.entries = append(m.entries, entry{kind: eHistNote, chap: "Your files:    " + files})
	}
	switch {
	case running != "":
		m.entries = append(m.entries, entry{kind: eHistNote, chap: fmt.Sprintf("This machine:  %s  (generation %d, %s)", running, runGen, runWhen)})
	case runGen > 0:
		m.entries = append(m.entries, entry{kind: eHistNote, chap: fmt.Sprintf("This machine:  generation %d (since %s), not from %s", runGen, runWhen, m.a.ConfigName)})
	}
	if len(vs) > 0 && running != "" && !runs(vs[0]) {
		m.entries = append(m.entries, entry{kind: eHistNote, chap: "⚠ They differ. Enter on a version shows your choices."})
	}
	m.entries = append(m.entries, entry{kind: eHead, chap: "Versions of your configuration " + m.a.ConfigName})
	for i, v := range vs {
		// undone: a later version has the files of the one before it
		undone := false
		if i > 0 && i+1 < len(vs) && vs[i+1].Content != "" {
			for _, w := range vs[:i] {
				undone = undone || w.Content == vs[i+1].Content
			}
		}
		m.hist = append(m.hist, histRow{ver: v, gens: of(v.ID), first: i == 0, runs: runs(v), undone: undone && !runs(v)})
		m.entries = append(m.entries, entry{kind: eHist, act: len(m.hist) - 1})
	}
	if len(gens) > 0 {
		m.entries = append(m.entries, entry{kind: eHead, chap: "On this machine: NixOS generations (the boot menu)"})
		for i, g := range gens {
			m.hist = append(m.hist, histRow{gen: true, g: g, first: i == 0})
			m.entries = append(m.entries, entry{kind: eHist, act: len(m.hist) - 1})
		}
	}
}

// histLine: the label, the detail and the badge of a history row.
func (m Model) histLine(r histRow) (icon, label, detail, badge string) {
	if r.gen {
		g := r.g
		icon, label = "·", fmt.Sprintf("generation %d", g.Number)
		detail = g.When.Format("2 Jan 15:04") + "  NixOS " + g.NixOS + " · kernel " + g.Kernel
		if rev := revisionLabel(g.Revision); rev != "" {
			detail += " · " + rev
		}
		switch {
		case g.Running && g.Default:
			icon, badge = "◉", pill("running · boot default", cGreen)
		case g.Running:
			icon, badge = "◉", pill("running", cGreen)
		case g.Default:
			badge = pill("boot default", cPeach)
		}
		return
	}
	v := r.ver
	icon, label = "·", v.ID
	detail = v.When.Format("2 Jan 15:04") + "  " + strings.Join(strings.Fields(v.Message), " ")
	// what it is, in words: your files, runs, undone, in the boot menu,
	// saved only (never put on this machine)
	var marks []string
	c := cSubtle
	if r.first {
		marks = append(marks, "your files")
		c = cPeach
	}
	if r.runs {
		icon, c = "◉", cGreen
		marks = append(marks, "runs")
	}
	var inMenu []string
	for _, g := range r.gens {
		if !g.Running {
			inMenu = append(inMenu, strconv.Itoa(g.Number))
		}
	}
	switch {
	case r.undone:
		marks = append(marks, "undone")
	case len(inMenu) > 0:
		marks = append(marks, "in boot menu · gen "+strings.Join(inMenu, ", "))
	case len(r.gens) == 0 && !r.runs:
		marks = append(marks, "saved only")
	}
	badge = pill(strings.Join(marks, " · "), c)
	return
}

func slicesContain(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

// revisionLabel: "from t480s e810b03a" for gennix:t480s:e810b03a.
func revisionLabel(rev string) string {
	f := strings.Split(rev, ":")
	if len(f) == 3 && f[0] == "gennix" {
		return "from " + f[1] + " " + f[2]
	}
	return ""
}

// histDetail: the details of a history row.
func (m *Model) histDetail(r histRow, w int) (title string, lines []string) {
	if r.gen {
		g := r.g
		title = fmt.Sprintf("Generation %d", g.Number)
		lines = append(lines, "Built "+g.When.Format("Monday 2 January 2006 15:04")+".",
			"NixOS "+g.NixOS+", Linux kernel "+g.Kernel+".")
		if rev := revisionLabel(g.Revision); rev != "" {
			lines = append(lines, "Made by gennix "+rev+" (that version is in the list above).")
		} else {
			lines = append(lines, "Not made by gennix (or before gennix recorded its version).")
		}
		switch {
		case g.Running:
			lines = append(lines, "", "This is what runs now.")
		default:
			lines = append(lines, "", "Enter: choose what to do with it (run it on this machine, or make your files like the version it came from).")
		}
		lines = append(lines, "", "Every generation is an entry in the boot menu: you can also choose it there when the computer starts.")
		return title, lines
	}
	v := r.ver
	title = "Version " + v.ID
	lines = append(lines, v.When.Format("Monday 2 January 2006 15:04")+".", "", strings.TrimSpace(v.Message), "")
	if len(r.gens) > 0 {
		var ns []string
		for _, g := range r.gens {
			s := strconv.Itoa(g.Number)
			if g.Running {
				s += " (running)"
			}
			ns = append(ns, s)
		}
		lines = append(lines, "Deployed as generation "+strings.Join(ns, ", ")+".", "")
	} else {
		lines = append(lines, "Saved only: it was never put on this machine.", "")
	}
	if r.undone {
		lines = append(lines, "Undone: a later version took it back.")
	}
	if r.runs && len(r.gens) == 0 {
		lines = append(lines, "Its files are exactly what this machine runs (the same as the version that was deployed).")
	}
	if r.first {
		lines = append(lines, "This is where your files are now.")
	}
	lines = append(lines, "Enter: choose what to do with it. Every choice says what happens and asks once more.")
	if s, err := m.a.ShowVersion(v.ID); err == nil {
		lines = append(lines, "", "What it changed:")
		lines = append(lines, strings.Split(strings.TrimRight(s, "\n"), "\n")...)
	}
	return title, lines
}

// activateHist: enter on a version or a generation shows what can be done
// with it, each choice saying what happens; the choice then asks once more.
func (m *Model) activateHist(i int) tea.Cmd {
	if i < 0 || i >= len(m.hist) {
		return nil
	}
	if hasPending(m) {
		m.setStatus(stWarn, "Save ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your waiting changes first")
		return nil
	}
	r := m.hist[i]
	var acts []action
	add := func(label, question string, run func(*Model) tea.Cmd) {
		acts = append(acts, action{key: "enter", label: label, explain: question, when: always, confirm: func(*Model) string { return question }, run: run})
	}
	restore := func(id, what string) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd {
			return m.run(what+" and verifying…", true, false, func(ctx context.Context) (string, error) { return m.a.Restore(ctx, id) })
		}
	}
	rollback := func(g deploy.Generation) {
		add(fmt.Sprintf("Run generation %d on this machine now (%s, NixOS %s)", g.Number, g.When.Format("2 Jan 15:04"), g.NixOS),
			fmt.Sprintf("Run generation %d on this machine? sudo asks your password; it is tried first and goes back by itself without your OK. Your files do not change.", g.Number),
			func(m *Model) tea.Cmd { return m.runOutside("rollback", strconv.Itoa(g.Number)) })
	}
	title := ""
	if r.gen {
		g := r.g
		title = fmt.Sprintf("Generation %d · what do you want to do?", g.Number)
		if !g.Running {
			rollback(g)
		}
		if f := strings.Split(g.Revision, ":"); len(f) == 3 && f[1] == m.a.ConfigName && len(m.hist) > 0 && m.hist[0].ver.ID != f[2] {
			add("Make my files like version "+f[2]+", the one this generation was built from",
				"Make your files like version "+f[2]+"? Saved as a new version (that can be undone too). Nothing on this machine changes until you apply it to the machine (A).",
				restore(f[2], "Making your files like version "+f[2]))
		}
	} else {
		v := r.ver
		title = "Version " + v.ID + " · what do you want to do?"
		runs := r.runs
		if r.first {
			if !runs {
				acts = append(acts, action{key: "enter", label: "Apply it to this machine: run this version (sudo, with a trial and a way back)", when: always,
					explain: "Builds this version and runs it: like A. sudo asks your password, you see what changes, it runs on trial, and without your OK it goes back by itself.",
					run:     func(m *Model) tea.Cmd { return m.runOutside("apply") }})
			}
			if i+1 < len(m.hist) && !m.hist[i+1].gen {
				prev := m.hist[i+1].ver
				after := " Nothing on this machine changes until you apply it to the machine (A)."
				if m.hist[i+1].runs {
					after = " Your files will then match what runs: there is nothing to deploy."
				}
				add("Undo it: make my files like the version before it ("+prev.ID+")",
					fmt.Sprintf("Undo version %s? Your files become like %s again; %s stays in the history as undone.", v.ID, prev.ID, v.ID)+after,
					restore(prev.ID, "Undoing version "+v.ID))
			}
		} else if len(m.hist) > 0 && !m.hist[0].gen && v.Content != "" && m.hist[0].ver.Content == v.Content {
			// your files are already exactly like this version
		} else {
			add("Make my files like this version ("+v.When.Format("2 Jan 15:04")+")",
				fmt.Sprintf("Make your files like version %s? Saved as a new version (that can be undone too). Nothing on this machine changes until you apply it to the machine (A).", v.ID),
				restore(v.ID, "Making your files like version "+v.ID))
		}
		for _, g := range r.gens {
			if !g.Running {
				rollback(g)
			}
		}
	}
	if len(acts) == 0 {
		m.setStatus(stDim, "Nothing to do: your files are already like this, and it is what runs")
		return nil
	}
	m.openChoices(title, acts)
	return nil
}
