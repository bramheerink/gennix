package ui

import (
	"fmt"
	"strings"

	"gennix/internal/app"
)

// While you type a value (or the name of a new user, drive, …) the panel at
// the top right becomes the input: what it is, what it is now, an example,
// and the field itself, instead of a single line at the bottom.

func (m Model) editPanel(w int) (string, []string) {
	var out []string
	add := func(s string) {
		for _, l := range wrap(s, w) {
			out = append(out, sText.Render(l))
		}
	}
	field := func() {
		in := m.input
		in.Width = max(10, w-4)
		out = append(out, "", fieldLine(in.View()), "")
	}
	if strings.HasPrefix(m.promptKind, "add:") {
		c, _ := collectionOf(strings.TrimPrefix(m.promptKind, "add:"))
		add(fmt.Sprintf("Choose a name for the new %s.", c.noun))
		field()
		out = append(out, sSubtle.Render("name: "+c.rule), sSubtle.Render("e.g.  "+c.example), "",
			keyHint("enter", "add")+"  "+keyHint("esc", "cancel"))
		return "Add a " + c.noun, out
	}
	o := m.editOpt
	out = append(out, sBold.Render(o.Name), softPill(fit(o.Type, w-4), cMauve))
	if ex := o.Explain(); ex.Text != "" {
		out = append(out, "")
		first := ex.Text
		if i := strings.Index(first, ". "); i > 0 && i < 240 {
			first = first[:i+1]
		}
		add(first)
	}
	if val, state := m.effective(o); val != "" {
		out = append(out, "", sSubtle.Render(fmt.Sprintf("now (%s): ", state))+sText.Render(fit(strings.Join(strings.Fields(val), " "), w-12)))
	}
	field()
	if ex := o.Explain(); ex.Example != "" {
		out = append(out, sSubtle.Render("example  ")+sText.Render(fit(ex.Example, w-9)))
	}
	if o.FreeText() {
		out = append(out, "")
		for _, l := range wrap("⚠ "+app.ReadableNote, w) {
			out = append(out, sYellow.Render(l))
		}
	}
	if m.readableAsked != "" && m.readableAsked == strings.TrimSpace(m.input.Value()) {
		out = append(out, "", keyHint("enter", "yes, readable by everyone")+"  "+keyHint("esc", "cancel"))
	} else {
		out = append(out, "", keyHint("enter", "confirm")+"  "+keyHint("esc", "cancel"))
	}
	return "Change", out
}

// fieldLine marks the input field.
func fieldLine(s string) string {
	return sAccent.Render("› ") + s
}
