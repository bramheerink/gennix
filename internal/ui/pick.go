package ui

import (
	"fmt"
	"regexp"
	"strings"

	"gennix/internal/app"
	"gennix/internal/nixexpr"
	"gennix/internal/optindex"
)

// The picker: options with known values (enums, locales, time zones,
// keyboard layouts, groups, kernel modules, packages, …) are chosen from a
// list instead of typed. Typing filters (or, for packages, searches the
// catalogue); enter chooses. Options that hold several values (a list, or a
// comma-separated string like xkb layouts) toggle entries instead. When the
// list is only suggestions (groups, users, …) what you typed can be used too.

type pickMode int

const (
	pickOne   pickMode = iota
	pickComma          // "us,th"
	pickArray          // [ "wheel" "audio" ]
)

func (m *Model) startPick(o optindex.Option, set app.ChoiceSet) {
	m.pickOpt, m.pickSet = o, set
	switch {
	case set.Domain.List && set.Domain.Name == "fixed":
		m.pickMode = pickComma
	case set.Domain.List:
		m.pickMode = pickArray
	default:
		m.pickMode = pickOne
	}
	m.open(vPick, nil, nil)
	n := len(set.Choices)
	switch {
	case set.Search != nil:
		m.search.Placeholder = "type to search all packages"
	case !set.Domain.Exhaustive:
		m.search.Placeholder = fmt.Sprintf("type to filter %d suggestions, or your own value", n)
	default:
		m.search.Placeholder = fmt.Sprintf("type to filter %d choices", n)
	}
	m.cursor = 0
	for m.cursor < len(m.entries)-1 && m.entries[m.cursor].kind == eHead {
		m.cursor++
	}
	cur := m.pickCurrent()
	for i, e := range m.entries {
		if len(cur) > 0 && valueText(e.choice.Value) == cur[0] {
			m.cursor = i
			break
		}
	}
}

func valueText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case nixexpr.Pkg:
		return string(x)
	case string:
		return x
	}
	return fmt.Sprint(v)
}

var (
	quoted  = regexp.MustCompile(`"([^"]*)"`)
	pkgRef  = regexp.MustCompile(`pkgs\.([A-Za-z0-9_.'-]+)`)
	bareRef = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_.'-]*`)
)

// pickCurrent is the option's value as it will be, as the texts of its parts.
func (m *Model) pickCurrent() []string {
	val, state := m.effective(m.pickOpt)
	s := strings.TrimSpace(val)
	if s == "" || s == "null" || state == "default" && m.pickMode != pickOne {
		if state == "default" {
			return nil
		}
	}
	isPkg := m.pickSet.Domain.Name == "package"
	switch m.pickMode {
	case pickArray:
		var parts []string
		switch {
		case isPkg && strings.Contains(s, "with pkgs"):
			body := s[strings.Index(s, "[")+1:]
			body = strings.TrimSuffix(strings.TrimSpace(body), "]")
			parts = bareRef.FindAllString(body, -1)
		case isPkg:
			for _, mm := range pkgRef.FindAllStringSubmatch(s, -1) {
				parts = append(parts, mm[1])
			}
		default:
			for _, mm := range quoted.FindAllStringSubmatch(s, -1) {
				parts = append(parts, mm[1])
			}
		}
		return parts
	case pickComma:
		s = strings.Trim(s, `"`)
		var parts []string
		for _, p := range strings.Split(s, ",") {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
		return parts
	}
	if isPkg {
		if mm := pkgRef.FindStringSubmatch(s); mm != nil {
			return []string{mm[1]}
		}
	}
	if u := literalInput(s); u != "" {
		s = u
	}
	s = strings.Trim(s, `"`)
	if s == "" || s == "null" {
		return nil
	}
	return []string{s}
}

func (m *Model) buildPick() {
	q := strings.TrimSpace(m.search.Value())
	ql := strings.ToLower(q)
	list := m.pickSet.Choices
	if q == "" {
		m.buildPickTop(list)
	}
	if m.pickSet.Search != nil && q != "" {
		list = m.pickSet.Search(q)
	}
	exact := false
	for _, c := range list {
		if m.pickSet.Search == nil && ql != "" && !strings.Contains(strings.ToLower(c.Label+" "+c.Note), ql) {
			continue
		}
		exact = exact || strings.EqualFold(c.Label, q)
		m.entries = append(m.entries, entry{kind: eChoice, choice: c, opt: m.pickOpt})
	}
	// suggestions only: what you typed is a choice too
	if q != "" && !exact && !m.pickSet.Domain.Exhaustive {
		own := entry{kind: eChoice, choice: optindex.Choice{Value: q, Label: q, Note: "use what you typed"}, opt: m.pickOpt}
		m.entries = append([]entry{own}, m.entries...)
	}
}

// choose applies the picked value (or toggles it in a list) as a pending change.
func (m *Model) choose(c optindex.Choice) {
	o := m.pickOpt
	if p, ok := c.Value.(regionProfile); ok {
		m.applyRegion(p)
		m.back()
		m.rebuildKeep()
		return
	}
	if c.Value == nil {
		m.unset(o)
		m.back()
		return
	}
	var v any = c.Value
	isPkg := m.pickSet.Domain.Name == "package"
	switch m.pickMode {
	case pickComma, pickArray:
		s := valueText(c.Value)
		var next []string
		found := false
		for _, p := range m.pickCurrent() {
			if p == s {
				found = true
				continue
			}
			next = append(next, p)
		}
		if !found {
			next = append(next, s)
		}
		if m.pickMode == pickComma {
			if len(next) == 0 {
				m.unset(o)
				return
			}
			v = strings.Join(next, ",")
			break
		}
		arr := make([]any, len(next))
		for i, p := range next {
			if isPkg {
				arr[i] = nixexpr.Pkg(p)
			} else {
				arr[i] = p
			}
		}
		v = arr
	}
	if !isPkg {
		if err := o.Validate(v); err != nil {
			m.setStatus(stErr, err.Error())
			return
		}
	}
	if b, ok := m.cur[o.Name]; ok && strings.TrimSpace(b.Value) == nixexpr.Value(v) {
		m.setPending(o.Name, nil)
	} else {
		m.setPending(o.Name, &app.Change{Option: o.Name, Value: v})
	}
	if m.pickMode == pickOne {
		m.back()
		m.rebuildKeep()
	}
}

// picked reports whether a choice is (part of) the current value.
func (m *Model) picked(c optindex.Choice) bool {
	if p, ok := c.Value.(regionProfile); ok {
		return m.regionIs(p)
	}
	for _, p := range m.pickCurrent() {
		if p == valueText(c.Value) {
			return true
		}
	}
	return false
}

// buildPickTop: before the full list, ready-made combinations (language and
// regional formats) and the values most people choose. Those stay in the
// full list too, so nothing seems to be missing there.
func (m *Model) buildPickTop(list []optindex.Choice) {
	if isLocaleOption(m.pickOpt.Name) {
		m.entries = append(m.entries, entry{kind: eHead, chap: "Language and formats together"})
		for _, r := range regionProfiles {
			m.entries = append(m.entries, entry{kind: eChoice, opt: m.pickOpt,
				choice: optindex.Choice{Value: r.P, Label: r.Label, Note: r.P.Note}})
		}
	}
	byValue := map[string]optindex.Choice{}
	for _, c := range list {
		byValue[valueText(c.Value)] = c
	}
	var common []entry
	for _, v := range m.pickOpt.Common() {
		if c, ok := byValue[v]; ok {
			common = append(common, entry{kind: eChoice, choice: c, opt: m.pickOpt})
		}
	}
	if len(common) == 0 && !isLocaleOption(m.pickOpt.Name) {
		return
	}
	if len(common) > 0 {
		m.entries = append(m.entries, entry{kind: eHead, chap: "Often chosen"})
		m.entries = append(m.entries, common...)
	}
	m.entries = append(m.entries, entry{kind: eHead, chap: "All values"})
}
