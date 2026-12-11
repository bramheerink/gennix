package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"gennix/internal/workspace"
)

// Files edited outside gennix (by hand, or by another tool) are not changes
// the TUI made, but they block saving and applying until they are kept as a
// version or thrown away. The TUI shows them, and s and r save or discard
// them the way gennix save and gennix discard do.

// refreshOutside reads which files differ from the latest version.
func (m *Model) refreshOutside() {
	m.outside = nil
	if m.a == nil || m.a.SystemConfig == "" || m.a.ConfigName == "system" {
		return
	}
	if d, err := workspace.Dirty(m.a.Dir()); err == nil {
		m.outside = d
	}
}

func hasOutside(m *Model) bool { return len(m.outside) > 0 }

// outsideNote is the header's word on them.
func (m Model) outsideNote() string {
	n := len(m.outside)
	if n == 1 {
		return "1 file edited outside gennix"
	}
	return fmt.Sprintf("%d files edited outside gennix", n)
}

// suggestMessage proposes a description of the edits: "Edit
// configuration.nix; add pkgs/a.nix and pkgs/b.nix".
func suggestMessage(edits []workspace.Edit) string {
	by := map[string][]string{}
	for _, e := range edits {
		by[e.Kind] = append(by[e.Kind], e.Path)
	}
	list := func(ps []string) string {
		switch {
		case len(ps) > 3:
			return strings.Join(ps[:2], ", ") + fmt.Sprintf(" and %d more", len(ps)-2)
		case len(ps) > 1:
			return strings.Join(ps[:len(ps)-1], ", ") + " and " + ps[len(ps)-1]
		}
		return ps[0]
	}
	var parts []string
	for _, k := range []struct{ kind, verb string }{{"changed", "edit"}, {"new", "add"}, {"deleted", "remove"}} {
		if ps := by[k.kind]; len(ps) > 0 {
			parts = append(parts, k.verb+" "+list(ps))
		}
	}
	s := strings.Join(parts, "; ")
	if s == "" {
		return "Own edits"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// startSaveOutside shows the edited files and asks for a description
// (a suggestion is filled in); enter saves.
func (m *Model) startSaveOutside() tea.Cmd {
	edits, err := workspace.Edits(m.a.Dir())
	if err != nil {
		m.setStatus(stErr, err.Error())
		return nil
	}
	if len(edits) == 0 {
		m.refreshOutside()
		m.setStatus(stDim, "Nothing to save: every file matches the latest version")
		return nil
	}
	var b strings.Builder
	b.WriteString("Edited outside gennix, not saved as a version yet:\n")
	for _, e := range edits {
		b.WriteString("  " + e.String() + "\n")
	}
	b.WriteString("\nSaving checks the whole configuration first, then keeps these files as one version (files that look like secrets are kept out).\n")
	if n := m.pendingCount(); n > 0 {
		fmt.Fprintf(&b, "Your %d pending changes in gennix stay waiting: s saves them afterwards.\n", n)
	}
	m.result, m.resultOK, m.lowOff = b.String(), true, 0
	m.promptKind, m.editing = "savemsg", true
	m.input.Placeholder = "what you changed"
	m.input.SetValue(suggestMessage(edits))
	m.input.CursorEnd()
	m.input.Focus()
	return nil
}

// saveOutside saves the edits as a version (gennix save).
func (m *Model) saveOutside(msg string) tea.Cmd {
	pending := m.pendingCount()
	return m.run("Checking the configuration with your edits and saving them…", true, false, func(ctx context.Context) (string, error) {
		s, err := m.a.Save(ctx, msg)
		if err == nil && pending > 0 {
			s += fmt.Sprintf("\nYour %d pending changes still wait: s saves them.\n", pending)
		}
		return s, err
	})
}

// discardQuestion: what r asks before throwing the edits away.
func (m *Model) discardQuestion() string {
	edits, _ := workspace.Edits(m.a.Dir())
	var changed, added []string
	for _, e := range edits {
		if e.Kind == "new" {
			added = append(added, e.Path)
		} else {
			changed = append(changed, e.String())
		}
	}
	q := "Throw away your unsaved edits?"
	if len(changed) > 0 {
		q = "Throw away your unsaved edits to " + strings.Join(changed, ", ") + "? They get their saved content back; this cannot be undone."
	}
	if len(added) > 0 {
		q += " New files are left alone (delete them yourself, or save them): " + strings.Join(added, ", ") + "."
	}
	return q
}

// discardOutside throws the edits away (gennix discard).
func (m *Model) discardOutside() tea.Cmd {
	return m.run("Throwing away your unsaved edits…", true, false, func(ctx context.Context) (string, error) {
		return m.a.Discard()
	})
}

// saveShort and discardShort are s's and r's words in the footer.
func (m Model) saveShort() string {
	if len(m.outside) > 0 {
		return "save edits"
	}
	return "save"
}

func (m Model) discardShort() string {
	if len(m.outside) > 0 && m.pendingCount() == 0 {
		return "discard edits"
	}
	return "discard"
}
