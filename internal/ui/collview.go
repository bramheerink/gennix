package ui

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"gennix/internal/app"
	"gennix/internal/collections"
)

// Collections (K): named sets of software and settings that are copied onto
// the configuration, never linked (docs/COLLECTIONS.md). Three screens:
//
//	vColls     the collections, and "save this configuration as one"
//	vCollPlan  what applying one does, item by item; enter on a different
//	           value takes the collection's; the top row copies
//	vCollPick  saving: tick what goes in; the top row asks a name

type collState struct {
	list    []collections.Collection
	id      string // the collection of the plan
	name    string
	offers  []app.Offer
	take    map[string]bool // options whose different value is replaced
	items   []pickItem      // saving: what this configuration could share
	skipped []collections.Skip
	title   string // saving: the name typed in the first question
}

type pickItem struct {
	it collections.Item
	on bool
}

func (m *Model) openColls() {
	if hasPending(m) {
		m.setStatus(stWarn, "Save ("+m.cmdKey("s")+") or discard ("+m.cmdKey("r")+") your waiting changes first")
		return
	}
	m.coll.list, _ = m.a.Collections()
	m.open(vColls, nil, nil)
}

func (m *Model) buildColls() {
	m.entries = append(m.entries, entry{kind: eHead, chap: "Collections · copied onto " + m.a.ConfigName + " when you apply one, never linked"})
	for i := range m.coll.list {
		m.entries = append(m.entries, entry{kind: eColl, act: i})
	}
	if len(m.coll.list) == 0 {
		m.entries = append(m.entries, entry{kind: eCollNote, chap: "No collections yet."})
	}
	m.entries = append(m.entries, entry{kind: eCollNew})
}

func (m *Model) buildCollPlan() {
	writes := 0
	for _, o := range m.coll.offers {
		if m.collWrites(o) {
			writes++
		}
	}
	m.entries = append(m.entries, entry{kind: eCollGo, act: writes})
	m.entries = append(m.entries, entry{kind: eHead, chap: m.coll.name + " → " + m.a.ConfigName})
	for i := range m.coll.offers {
		m.entries = append(m.entries, entry{kind: eCollOffer, act: i})
	}
	if c := m.collByID(m.coll.id); c != nil && len(c.Skipped) > 0 {
		m.entries = append(m.entries, entry{kind: eHead, chap: "Not copied"})
		for _, s := range c.Skipped {
			m.entries = append(m.entries, entry{kind: eCollNote, chap: s.What + ": " + s.Why})
		}
	}
}

func (m *Model) buildCollPick() {
	on := 0
	for _, p := range m.coll.items {
		if p.on {
			on++
		}
	}
	m.entries = append(m.entries, entry{kind: eCollSave, act: on})
	m.entries = append(m.entries, entry{kind: eHead, chap: "From " + m.a.ConfigName + " · enter or space ticks"})
	for i := range m.coll.items {
		m.entries = append(m.entries, entry{kind: eCollItem, act: i})
	}
	if len(m.coll.skipped) > 0 {
		m.entries = append(m.entries, entry{kind: eHead, chap: "Cannot go into a collection"})
		for _, s := range m.coll.skipped {
			m.entries = append(m.entries, entry{kind: eCollNote, chap: s.What + ": " + s.Why})
		}
	}
}

func (m *Model) collByID(id string) *collections.Collection {
	for i := range m.coll.list {
		if m.coll.list[i].ID == id {
			return &m.coll.list[i]
		}
	}
	return nil
}

// collWrites: applying writes this offer.
func (m *Model) collWrites(o app.Offer) bool {
	return o.State == app.OfferAdd || o.State == app.OfferJoin || o.State == app.OfferDiffers && m.coll.take[o.Item.Option]
}

// openPlan compares the collection with the configuration (nothing changes).
func (m *Model) openPlan(c collections.Collection) {
	_, offers, err := m.a.PlanCollection(context.Background(), c.ID)
	if err != nil {
		m.setStatus(stErr, err.Error())
		return
	}
	m.coll.id, m.coll.name, m.coll.offers, m.coll.take = c.ID, c.Name, offers, map[string]bool{}
	m.open(vCollPlan, nil, nil)
}

// openPick starts saving a collection: everything that can be shared is
// listed, ticked except users (a collection is often for other people).
func (m *Model) openPick() {
	items, skipped, err := m.a.CopyableItems(context.Background())
	if err != nil {
		m.setStatus(stErr, err.Error())
		return
	}
	m.coll.items, m.coll.skipped = nil, skipped
	for _, it := range items {
		if it.Option == "" {
			for _, p := range it.Pkgs {
				m.coll.items = append(m.coll.items, pickItem{it: collections.Item{Pkgs: []string{p}}, on: true})
			}
			continue
		}
		m.coll.items = append(m.coll.items, pickItem{it: it, on: !strings.HasPrefix(it.Option, "users.")})
	}
	m.open(vCollPick, nil, nil)
}

func (m *Model) activateColl(e entry) tea.Cmd {
	switch e.kind {
	case eColl:
		if e.act < len(m.coll.list) {
			m.openPlan(m.coll.list[e.act])
		}
	case eCollNew:
		m.openPick()
	case eCollOffer, eCollItem:
		m.toggleColl(e)
	case eCollGo:
		return m.confirmApplyColl()
	case eCollSave:
		if e.act == 0 {
			m.setStatus(stWarn, "Tick at least one setting or program first")
			return nil
		}
		m.coll.title = ""
		m.promptKind = "collname"
		m.editing = true
		m.input.Placeholder = "a name, e.g. Office laptop"
		m.input.SetValue("")
		m.input.Focus()
	}
	return nil
}

// toggleColl: a different value is taken or kept; an item to save is ticked
// or not.
func (m *Model) toggleColl(e entry) {
	switch e.kind {
	case eCollOffer:
		if e.act < len(m.coll.offers) {
			o := m.coll.offers[e.act]
			if o.State != app.OfferDiffers {
				m.setStatus(stDim, "Only a different value is a choice; the rest is decided")
				return
			}
			m.coll.take[o.Item.Option] = !m.coll.take[o.Item.Option]
		}
	case eCollItem:
		if e.act < len(m.coll.items) {
			m.coll.items[e.act].on = !m.coll.items[e.act].on
		}
	default:
		return
	}
	keep := m.cursor
	m.rebuild()
	m.cursor = min(keep, max(0, len(m.entries)-1))
}

func (m *Model) confirmApplyColl() tea.Cmd {
	var take []string
	readable, n := false, 0
	for _, o := range m.coll.offers {
		if m.collWrites(o) {
			n++
			readable = readable || o.Readable
			if o.State == app.OfferDiffers {
				take = append(take, o.Item.Option)
			}
		}
	}
	if n == 0 {
		m.setStatus(stDim, "Nothing to copy: "+m.a.ConfigName+" already has it, or you keep your own values")
		return nil
	}
	q := fmt.Sprintf("Copy %s of %s into %s? NixOS checks the whole configuration first; it becomes one version that you can undo. Nothing on this machine changes until you apply it to the machine (A).", items(n), m.coll.name, m.a.ConfigName)
	if readable {
		q += " " + app.ReadableNote
	}
	id, name := m.coll.id, m.coll.name
	m.ask(q, []string{"enter"}, func(m *Model) tea.Cmd {
		m.back()
		return m.run("Copying "+name+" and verifying…", true, false, func(ctx context.Context) (string, error) {
			return m.a.ApplyCollection(ctx, id, take, readable)
		})
	})
	return nil
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// collID: the file name for a collection's name ("Office laptop" → office-laptop).
func collID(name string) string {
	s := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	return s
}

// collPrompt handles the answers while saving: first the name, then the
// description (may stay empty).
func (m *Model) collPrompt(kind, val string) tea.Cmd {
	switch kind {
	case "collname":
		if val == "" {
			return nil
		}
		id := collID(val)
		if collections.ValidID(id) != nil {
			m.setStatus(stWarn, "Use letters or digits in the name")
			return nil
		}
		if m.collByID(id) != nil {
			m.setStatus(stWarn, "There is already a collection called "+val+" ("+id+"); choose another name")
			return nil
		}
		m.coll.title = val
		m.promptKind = "colldesc"
		m.editing = true
		m.input.Placeholder = "what it is for (optional), e.g. what every office laptop has"
		m.input.SetValue("")
		m.input.Focus()
		return nil
	case "colldesc":
		var opts, pkgs []string
		for _, p := range m.coll.items {
			switch {
			case !p.on:
			case p.it.Option == "":
				pkgs = append(pkgs, p.it.Pkgs...)
			default:
				opts = append(opts, p.it.Option)
			}
		}
		title, id := m.coll.title, collID(m.coll.title)
		m.back()
		return m.run("Saving the collection "+title+"…", false, false, func(ctx context.Context) (string, error) {
			s, err := m.a.SaveCollection(ctx, id, title, val, opts, pkgs, false)
			if err == nil {
				s = strings.Replace(s, "Put it on a configuration with: gennix collection apply "+id, "Copy it onto a configuration: K, then choose it", 1)
			}
			return s, err
		})
	}
	return nil
}

// collRow: how a row of the collection screens looks.
func (m Model) collRow(e entry) (icon, label, detail, badge string, ok bool) {
	switch e.kind {
	case eColl:
		if e.act < len(m.coll.list) {
			c := m.coll.list[e.act]
			icon, label = "▣", c.Name
			detail = strings.SplitN(c.Description, "\n", 2)[0]
			badge = softPill(items(len(c.Items)), cSubtle)
		}
	case eCollNew:
		icon, label, detail = "＋", "  Save this configuration as a new collection…", "tick what goes in"
	case eCollGo:
		icon = "▶"
		label = "  Copy " + items(e.act) + " into " + m.a.ConfigName
		if e.act == 0 {
			label = "  Nothing to copy"
		}
		detail = "one version, checked by NixOS"
	case eCollSave:
		icon, label, detail = "▶", "  Save "+items(e.act)+" as a collection…", "asks a name"
	case eCollNote:
		icon, label = "·", e.chap
	case eCollOffer:
		if e.act < len(m.coll.offers) {
			o := m.coll.offers[e.act]
			label = o.Item.Text()
			switch o.State {
			case app.OfferAdd:
				icon, badge = "+", pill("added", cGreen)
			case app.OfferJoin:
				icon, badge, detail = "+", pill("joined", cGreen), "yours: "+o.Current
			case app.OfferSame:
				icon, badge = "=", softPill("already like this", cSubtle)
			case app.OfferDiffers:
				if m.coll.take[o.Item.Option] {
					icon, badge, detail = "~", pill("replaces yours", cPeach), "yours: "+o.Current
				} else {
					icon, badge, detail = "?", pill("yours is kept", cYellow), "yours: "+o.Current
				}
			case app.OfferKept:
				icon, badge = "·", softPill("yours (computed)", cSubtle)
			default:
				icon, badge = "✗", pill("not written", cRed)
			}
		}
	case eCollItem:
		if e.act < len(m.coll.items) {
			p := m.coll.items[e.act]
			icon = "☐"
			if p.on {
				icon = "☑"
			}
			label = p.it.Text()
		}
	default:
		return "", "", "", "", false
	}
	return icon, label, detail, badge, true
}

// collDetail: the details of the selected row.
func (m Model) collDetail(e entry) (title string, lines []string, ok bool) {
	switch e.kind {
	case eColl:
		if e.act >= len(m.coll.list) {
			return "", nil, false
		}
		c := m.coll.list[e.act]
		title = c.Name
		if c.Description != "" {
			lines = append(lines, c.Description, "")
		}
		for _, it := range c.Items {
			lines = append(lines, "  "+it.Text())
		}
		for _, s := range c.Skipped {
			lines = append(lines, "  ✗ "+s.What+": not copied, "+s.Why)
		}
		lines = append(lines, "", "Enter: see what copying it into "+m.a.ConfigName+" would do. Nothing changes yet.", "", "File: "+c.Path)
	case eCollNew:
		title = "Save as a collection"
		lines = []string{"Tick the software and settings of " + m.a.ConfigName + " that belong together, and give them a name.",
			"A collection is a plain .nix file in ~/nixos/collections. Copying it onto a configuration later is a one-time copy: changing the collection afterwards changes no configuration, and the other way round.",
			"Hardware, disks, the machine's name, file paths, computed values and secrets never go into a collection."}
	case eCollGo:
		title = "Copy into " + m.a.ConfigName
		lines = []string{"Writes the items marked + and ~ into your configuration, as one version. NixOS checks the whole configuration first; if anything is wrong, nothing is written.",
			"A different value (?) stays yours unless you choose it with enter.",
			"Nothing on this machine changes until you apply it to the machine (A). The version can be undone from the history (u)."}
	case eCollSave:
		title = "Save as a collection"
		lines = []string{"Asks a name and what it is for, then writes ~/nixos/collections/<name>.nix and keeps it as a version. It never replaces a collection that exists."}
	case eCollOffer:
		if e.act >= len(m.coll.offers) {
			return "", nil, false
		}
		o := m.coll.offers[e.act]
		title = o.Item.Text()
		switch o.State {
		case app.OfferAdd:
			lines = []string{"Your configuration does not have this yet: it is added."}
		case app.OfferJoin:
			lines = []string{"Your list is " + o.Current + ". The entries it misses are added; nothing of yours is removed."}
		case app.OfferSame:
			lines = []string{"Your configuration already has this. Nothing to do."}
		case app.OfferDiffers:
			lines = []string{"Yours: " + o.Current, "Enter or space: choose which one. Yours is kept unless you choose the collection's."}
		case app.OfferKept:
			lines = []string{o.Why}
		default:
			lines = []string{"Not written: " + o.Why}
		}
		if o.Readable && m.collWrites(o) {
			lines = append(lines, "", app.ReadableNote)
		}
	case eCollItem:
		if e.act >= len(m.coll.items) {
			return "", nil, false
		}
		p := m.coll.items[e.act]
		title = p.it.Text()
		lines = []string{"Enter or space: put it in the collection or leave it out."}
		if strings.HasPrefix(p.it.Option, "users.") {
			lines = append(lines, "A user is left out at first: a collection is often for machines of other people.")
		}
	case eCollNote:
		title, lines = "Not copied", []string{e.chap}
	default:
		return "", nil, false
	}
	return title, lines, true
}

// items: "1 item", "3 items".
func items(n int) string {
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}
