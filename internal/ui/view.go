package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"gennix/internal/app"
	"gennix/internal/buildinfo"
	"gennix/internal/nixexpr"
	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
)

func (m Model) View() string {
	if m.width < 70 || m.height < 18 {
		return "Window too small (at least 70×18)"
	}
	if m.view == vReport {
		return m.reportView()
	}
	if m.dep != nil {
		return m.deployView()
	}
	bodyH := m.height - 3
	lw := m.width * 45 / 100
	rw := m.width - lw
	lowH := max(8, bodyH*45/100)
	topH := bodyH - lowH

	left := panel(m.breadcrumb(), m.leftLines(lw-3), lw, bodyH, !m.editing && m.panelFocus == 0)
	detailTitle := "Details"
	if e, ok := m.selected(); ok && e.kind == eOpt {
		detailTitle = "Option"
	}
	lowTitle := "Changes"
	if n := m.pendingCount(); n > 0 {
		lowTitle = fmt.Sprintf("Pending changes · %d", n)
	} else if m.result != "" {
		lowTitle = "Result"
	}
	detail := m.detailLines(rw - 3)
	if m.editing && (m.promptKind == "" && m.newFrom == "" || strings.HasPrefix(m.promptKind, "add:")) {
		detailTitle, detail = m.editPanel(rw - 3)
	}
	right := lipgloss.JoinVertical(lipgloss.Left,
		panel(detailTitle, detail, rw, topH, m.editing),
		panel(lowTitle, m.lowerLines(rw-3, lowH-2), rw, lowH, m.panelFocus == 1))
	screen := lipgloss.JoinVertical(lipgloss.Left, m.header(), lipgloss.JoinHorizontal(lipgloss.Top, left, right), m.footer())
	if m.confirmFn != nil {
		return m.popup(screen) // a question: a box in the middle, over everything
	}
	return screen
}

func (m Model) header() string {
	logo := lipgloss.NewStyle().Background(cNixDeep).Foreground(lipgloss.Color("#FFFFFF")).Bold(true).Padding(0, 1).Render("◈ gennix")
	if f := m.flag(); f != "" {
		logo += " " + f
	}
	cfg := softPill("no configuration · press C", cSubtle)
	if m.a.ConfigName != "" {
		cfg = softPill("● "+m.a.ConfigName, cNixLight)
		if _, err := os.Stat(filepath.Join(m.a.Dir(), "flake.nix")); err == nil {
			cfg += " " + softPill("flake", cMauve)
		}
		if m.a.Remote != "" {
			// deployed to another machine: what runs there is in the status line
			cfg += " " + softPill("→ "+string(m.a.Remote), cMauve)
		} else if m.store != nil && m.store.Deployed() == m.a.ConfigName {
			cfg += " " + pill("running", cGreen)
		}
		if m.a.Untrusted != "" {
			cfg += " " + pill("NOT REVIEWED · T", cRed)
		}
	}
	state := sSubtle.Render("✓ nothing pending")
	if n := m.pendingCount(); n > 0 {
		state = pill(fmt.Sprintf("● %d pending", n), cYellow) + sSubtle.Render("  "+m.cmdKey("s")+" to save")
	}
	if len(m.outside) > 0 {
		if m.pendingCount() > 0 {
			state += sPeach.Render(" · " + m.outsideNote())
		} else {
			state = pill("✎ "+m.outsideNote(), cYellow) + sSubtle.Render("  "+m.cmdKey("s")+" saves · "+m.cmdKey("r")+" discards")
		}
	}
	if m.busy != "" {
		state = pill(spinFrame[m.spin%len(spinFrame)]+" working", cMauve)
	}
	right := ""
	if m.ox != nil {
		right = sSubtle.Render(fmt.Sprintf("%s · %d options · %d packages", m.ox.Channel, len(m.ox.Opts), len(m.ix.Pkgs)))
		// which NixOS the lists are for (they follow the one your configuration
		// uses, in the background), not how old they are
		switch rel := pkgindex.Release(m.ox.Channel); {
		case m.syncing:
			right += sPeach.Render(" · checking the lists…")
		case rel != "":
			rel = strings.TrimPrefix(rel, "nixos-")
			if f := strings.Split(rel, "."); len(f) > 3 {
				rel = strings.Join(f[:3], ".") // 26.11.1731
			}
			if m.listsBehind {
				right += sPeach.Render(" · ! lists for NixOS " + rel + ", not yours · R refreshes")
			} else {
				right += sSubtle.Render(" · lists for NixOS " + rel)
			}
		case time.Since(m.ox.Updated) > 30*24*time.Hour:
			// (a flake: no release to follow) old lists can miss new programs
			right += sPeach.Render(" · ! lists " + m.ox.Age() + " old · R refreshes")
		}
	}
	quiet := m.pendingCount() == 0 && len(m.outside) == 0 && m.busy == "" // state says only "✓ nothing pending"
	var extra string
	if m.a.Home {
		extra += " " + pill("HOME · "+m.a.HomeUser(), cMauve)
	}
	if m.advanced {
		extra += " " + pill("ADVANCED", cRed)
	}
	// In a narrow window the header sheds detail in this order: the lists'
	// details on the right, "nothing pending", the long words of the state
	// and update pills, and last the update pill itself. Newer NixOS code has
	// its own pill, whatever the state.
	type variant struct {
		right, quietOK, shortDrift, shortUp, noUp bool
	}
	render := func(v variant) (string, string) {
		s := state
		if quiet && !v.quietOK {
			s = ""
		}
		d := m.driftPill()
		if v.shortDrift {
			d = m.driftPillShort()
		}
		if d != "" {
			if s != "" {
				s += "  "
			}
			s += d
		}
		up := m.updatePill(v.shortUp)
		if up != "" && !v.noUp {
			s += " " + up
		}
		r := ""
		if v.right {
			r = right
		}
		return logo + " " + cfg + "  " + s + extra, r
	}
	variants := []variant{
		{right: true, quietOK: true},
		{quietOK: true},
		{},
		{shortUp: true},
		{shortUp: true, shortDrift: true},
		{shortDrift: true, noUp: true},
	}
	var left string
	for _, v := range variants {
		var r string
		left, r = render(v)
		if lipgloss.Width(left)+lipgloss.Width(r)+1 <= m.width {
			right = r
			break
		}
		right = ""
	}
	gap := max(1, m.width-lipgloss.Width(left)-lipgloss.Width(right)-1)
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) breadcrumb() string {
	switch m.view {
	case vActions:
		return m.paletteTitle
	case vSettings:
		return "Settings"
	case vHistory:
		return "History · versions and generations"
	case vColls:
		return "Collections"
	case vCollPlan:
		return "Collections › " + m.coll.name
	case vCollPick:
		return "Collections › save as a new one"
	case vStart:
		return "Configurations"
	case vGroups:
		return m.cat.Name
	case vOpts:
		return m.cat.Name + " › " + m.group.Key
	case vMine:
		if m.a.Home {
			return "My home: " + m.a.HomeUser()
		}
		return "My machine: " + m.a.ConfigName
	case vRegion:
		return "Language and region"
	case vPick:
		if m.pickMode != pickOne {
			return "Choose " + m.pickOpt.Name + " (several allowed)"
		}
		if k, ok := strings.CutPrefix(m.pickOpt.Name, regionPick); ok {
			if k == "presets" {
				return "Language and region › ready-made combinations"
			}
			return "Language and region › " + aspectOf(k).label
		}
		return "Choose " + m.pickOpt.Name
	case vSearch:
		if m.cat != nil {
			return "Add to " + m.cat.Name
		}
		return "Search"
	case vPkgs:
		return fmt.Sprintf("Software · %d installed", m.installedCount())
	case vApp:
		return "Software › " + m.appTitle()
	case vItem:
		c, _ := collectionOf(m.itemPrefix)
		return "New " + c.noun + " › " + m.itemName
	}
	if m.a.Home {
		return "Your home settings (" + m.a.HomeUser() + ")"
	}
	return "All settings"
}

func (m Model) leftLines(w int) []string {
	var out []string
	if m.searching() {
		// the mode shows: typing in the field (bright, a heavy line under it)
		// or in the list (the field greyed out)
		if m.typing() {
			mode := pill("typing", cNixLight) + " "
			out = append(out, mode+m.search.View(), lipgloss.NewStyle().Foreground(cNixLight).Render(strings.Repeat("━", w)))
		} else {
			out = append(out, sSubtle.Render(fit(stripANSI(m.search.View()), w-12))+"  "+sSubtle.Render("/: search"), sSubtle.Render(strings.Repeat("─", w)))
		}
	}
	if m.ox == nil && m.view != vStart {
		if m.loadErr != nil {
			return append(out, sRed.Render(fit(m.loadErr.Error(), w)))
		}
		return append(out, sSubtle.Render(spinFrame[m.spin%len(spinFrame)]+" loading catalogues…"))
	}
	if len(m.entries) == 0 {
		msg := "Nothing found"
		if m.view == vSearch && m.search.Value() != "" {
			msg = "Nothing found. Not everything is a NixOS option: how your desktop looks (dark mode, wallpaper) is set in its own settings app. Looking for a program? Press esc, then p."
		}
		if m.view == vPkgs && m.search.Value() == "" {
			msg = "No software installed yet — type to search"
		}
		for _, l := range wrap(msg, w) {
			out = append(out, sSubtle.Render(l))
		}
		return out
	}
	end := min(len(m.entries), m.offset+m.listHeight())
	for i := m.offset; i < end; i++ {
		out = append(out, m.entryLine(m.entries[i], i, w, i == m.cursor))
	}
	if len(m.entries) > m.listHeight() {
		out = append(out, sSubtle.Render(fmt.Sprintf("  %d/%d", m.cursor+1, len(m.entries))))
	}
	return out
}

// entryLine renders one list row: an icon or marker, a label, and a dimmer
// detail column. The selected row gets an accent bar and a highlighted background.
func (m Model) entryLine(e entry, idx, w int, sel bool) string {
	if e.nested { // under its program in the software list
		const ind = "    "
		e.nested = false
		line := m.entryLine(e, idx, w-len(ind), sel)
		if sel {
			return lipgloss.NewStyle().Background(cSelBg).Render(ind) + line
		}
		return ind + line
	}
	icon, iconSt := " ", sSubtle
	label, labelSt := "", sText
	detail, detailSt := "", sSubtle
	badge := ""

	switch e.kind {
	case eConfig:
		icon, iconSt = "○", sAccent
		label = e.cfg.Name
		detail = e.cfg.From
		if e.cfg.Name == m.a.ConfigName {
			icon, iconSt = "▸", sGreen
			labelSt = sGreen.Bold(true)
		}
		if m.store.Deployed() == e.cfg.Name {
			badge = pill("running", cGreen)
		}
	case eInspectNew:
		icon, iconSt, label, labelSt = "?", sAccent, "Look at a configuration — yours or someone else's", sAccent
		detail = "explains what it does, then adopt it"
	case eNewSystem:
		icon, iconSt, label, labelSt = "+", sMauve, "New from the current system", sMauve
		detail = "continue where this machine is now"
	case eNewClean:
		icon, iconSt, label, labelSt = "+", sMauve, "New clean configuration", sMauve
		detail = "minimal, keeps this machine's hardware"
	case eNewCopy:
		icon, iconSt, label, labelSt = "+", sMauve, "New copy of "+m.a.ConfigName, sMauve
		detail = "experiment safely"
	case eSoftware:
		icon, iconSt = dot, sPeach
		label, labelSt = withIcon("Software"), sText.Bold(true)
		detail = fmt.Sprintf("%d installed", m.installedCount())
		if len(m.addPkgs)+len(m.rmPkgs) > 0 {
			badge = pill(fmt.Sprintf("● %d", len(m.addPkgs)+len(m.rmPkgs)), cYellow)
		}
	case eCat:
		icon = dot
		iconSt = lipgloss.NewStyle().Foreground(catColor[idx%len(catColor)])
		label, labelSt = withIcon(e.cat.Name), sText.Bold(true)
		detail = fmt.Sprintf("%d", e.cat.Count)
		if n := m.catSet[e.cat]; n > 0 {
			badge = softPill(fmt.Sprintf("✓ %d", n), cGreen)
		}
		if n := m.catPend[e.cat]; n > 0 {
			badge += " " + pill(fmt.Sprintf("● %d", n), cYellow)
		}
	case eGroup:
		icon, iconSt = "◦", sSubtle
		label = e.group.Key
		detail = e.group.Title
		if n := m.groupSet[e.group]; n > 0 {
			icon, iconSt = "●", sGreen
			badge = softPill(fmt.Sprintf("✓ %d", n), cGreen)
		}
		if m.groupPend[e.group] > 0 {
			icon, iconSt = "●", sYellow
		}
	case eChap:
		set, pend := m.mineCounts()
		icon, iconSt = "▸", sSubtle
		if m.openChap[e.chap] {
			icon = "▾"
		}
		label, labelSt = withIcon(e.chap), sSubtle
		if set[e.chap] > 0 || pend[e.chap] > 0 {
			iconSt, labelSt = sAccent, sText.Bold(true)
		}
		icon = e.short + icon // a chapter inside Server software
		if e.chap == serverFold {
			detail = "for running servers: web, databases, mail, monitoring, … (home servers: Store › Home server)"
		}
		if n := set[e.chap]; n > 0 {
			badge = softPill(fmt.Sprintf("✓ %d", n), cGreen)
		}
		if n := pend[e.chap]; n > 0 {
			badge += " " + pill(fmt.Sprintf("● %d", n), cYellow)
		}
	case eRegion:
		icon, iconSt, labelSt = "◆", sAccent, sAccent.Bold(true)
		label = "  Language and formats"
		detail = m.regionNow() + " · enter to choose a combination"
	case eAddItem:
		icon, iconSt, labelSt = "＋", sGreen, sGreen
		if c, ok := collectionOf(e.short); ok {
			label = "  add a " + c.noun + "…"
			detail = c.prefix + ".<name>"
		}
	case eColl, eCollNew, eCollGo, eCollOffer, eCollItem, eCollSave, eCollNote:
		icon, label, detail, badge, _ = m.collRow(e)
		iconSt = sAccent
		switch e.kind {
		case eCollNote:
			iconSt, labelSt = sSubtle, sSubtle
		case eCollNew, eCollGo, eCollSave:
			iconSt, labelSt = sGreen, sGreen.Bold(true)
		}
	case eSetting:
		icon, label, detail = m.settingRow(e.short)
		iconSt = sAccent
	case eHistNote:
		label, labelSt = e.chap, sYellow.Bold(true)
	case eHist:
		if e.act < len(m.hist) {
			icon, label, detail, badge = m.histLine(m.hist[e.act])
			iconSt = sGreen
		}
	case eSearchMore:
		icon, iconSt, labelSt = "＋", sMauve, sMauve
		label = fmt.Sprintf("  %d more %s…", e.act, e.short)
	case eAction:
		if e.act < len(m.palette) {
			a := m.palette[e.act]
			icon, iconSt = "›", sAccent
			label = a.label
			badge = keyHint(a.key, "")
			if a.key == "enter" {
				badge = "" // a choice for one row: no key of its own
			}
		}
	case eAppAll:
		icon, iconSt, labelSt = "＋", sMauve, sMauve
		a, title := m.appFor(e)
		if a != nil {
			label = fmt.Sprintf("  search all %d settings of %s…", m.appSettingsCount(a), title)
		}
	case eAddIn:
		icon, iconSt, labelSt = "＋", sMauve, sMauve
		label = "  search all settings of " + e.chap + "…"
		if e.cat != nil {
			label = fmt.Sprintf("  search all %d settings of %s…", e.cat.Count, e.chap)
		}
	case eMine, eSuggest:
		val, _ := m.effective(e.opt)
		isBool := e.opt.Type == "boolean" || e.opt.Type == "null or boolean"
		name := e.opt.Name
		if isBool {
			name = strings.TrimSuffix(name, ".enable") // on/off says it already
		}
		label = "  " + name
		detail = app.CleanText(strings.Join(strings.Fields(val), " "))
		switch {
		case isBool && val == "true":
			icon, iconSt, detail = "◉", sGreen, "on"
		case isBool:
			icon, iconSt, detail = "○", sSubtle, "off"
		default:
			icon, iconSt = "✓", sGreen
		}
		if b, ok := m.cur[e.opt.Name]; ok && b.Kind == nixsrc.Code {
			icon, iconSt, detail = "ƒ", sMauve, b.Detail
		}
		detailSt = sGreen
		if e.kind == eSuggest {
			// not in your file: say so, and that the value is only NixOS's default
			// (another module may still change it on your machine)
			icon, iconSt, labelSt, detailSt = "○", sSubtle, sSubtle, sSubtle
			detail = "default " + detail + " · not in your file"
		}
		for k, c := range m.optCh { // its whole block is being removed (D)
			if c.Unset && strings.HasPrefix(e.opt.Name, k+".") {
				icon, iconSt, labelSt, detailSt, detail = "−", sYellow, sYellow, sYellow, "remove (with all of "+k+")"
			}
		}
		if c, ok := m.optCh[e.opt.Name]; ok {
			labelSt, detailSt = sYellow, sYellow
			switch {
			case c.Unset:
				icon, iconSt, detail = "−", sYellow, "remove (back to the default)"
			case !m.has(e.opt.Name):
				icon, iconSt = "＋", sYellow
			default:
				icon, iconSt = dot, sYellow
			}
		}
		if e.opt.Advanced() {
			badge = pill("advanced", cPeach)
		}
		if _, ok := optindex.BlockOf(e.opt.Name); ok {
			badge += " " + pill("turned off: security", cRed)
		} else if e.opt.HoldsSecret() {
			badge += " " + pill("plain-text secret", cRed)
		}
	case eOpt:
		label = e.opt.Name
		if e.short != "" {
			label = e.short
		}
		if m.view == vOpts && strings.HasPrefix(label, m.group.Key+".") {
			label = strings.TrimPrefix(label, m.group.Key+".")
		}
		val, state := m.effective(e.opt)
		detail = app.CleanText(strings.Join(strings.Fields(val), " ")) // one line, also for [\n  22\n]
		isBool := e.opt.Type == "boolean" || e.opt.Type == "null or boolean"
		switch {
		case isBool && val == "true":
			icon, iconSt, detail = "◉", sGreen, "on"
		case isBool:
			icon, iconSt, detail = "○", sSubtle, "off"
		default:
			icon, iconSt = "·", sSubtle
		}
		switch state {
		case "pending":
			icon, iconSt, detailSt = dot, sYellow, sYellow
			labelSt = sYellow
		case "set":
			detailSt = sGreen
			if !isBool {
				icon, iconSt = "✓", sGreen
			}
		}
		if state == "default" && isBool {
			detail += " (default)"
		}
		if e.opt.Advanced() {
			badge = pill("advanced", cPeach)
		}
		if _, ok := optindex.BlockOf(e.opt.Name); ok {
			badge += " " + pill("turned off: security", cRed)
		} else if e.opt.HoldsSecret() {
			badge += " " + pill("plain-text secret", cRed)
		}
		if strings.HasPrefix(e.opt.Source, "yours:") {
			badge += " " + softPill("yours", cMauve)
		}
	case ePkg:
		on := m.isInstalled(e.pkg.Attr)
		icon, iconSt = "○", sSubtle
		if on {
			icon, iconSt, labelSt = "◉", sGreen, sGreen
		}
		if m.pkgPending(e.pkg.Attr) {
			iconSt, labelSt = sYellow, sYellow
		}
		label = e.pkg.Attr
		if _, ok := m.appOf(e.pkg.Attr); ok && m.pkgList() && e.short != "install" {
			if m.expanded == e.pkg.Attr {
				label = "▾ " + label
			} else {
				label = "▸ " + label
			}
		}
		desc := e.pkg.Desc
		if m.ix != nil {
			if info, ok := m.ix.Info(e.pkg.Attr); ok && info.Blurb != "" {
				desc = info.Blurb
			}
		}
		if e.chap != "" { // inside a store group
			label = "  " + label
		}
		detail = sPeach.Render(e.pkg.Version) + "  " + desc
		if e.short == "install" { // the program itself, first under its open row
			label = "the program " + e.pkg.Attr
			detail = "not installed · enter installs it"
			if on {
				detail = "installed · enter removes it"
			}
		}
		if pkgindex.IsFavorite(e.pkg.Attr) {
			detail = sYellow.Render("★ ") + detail
		}
	case eHead:
		label, labelSt = e.chap, sAccent.Bold(true)
	case eAspect:
		icon, iconSt = "◦", sSubtle
		if e.short == "presets" {
			icon, iconSt, label, labelSt = "◆", sAccent, "Choose a combination…", sAccent
			detail = m.regionNow()
			break
		}
		label = fmt.Sprintf("%-20s", aspectOf(e.short).label)
		detail, _ = m.outcome(e.short, m.localeVals(nil))
		detailSt = sText
		if m.regionPending(e.short) {
			icon, iconSt = "●", sYellow
			detailSt = sYellow
		}
	case eChoice:
		icon, iconSt = "○", sSubtle
		if m.picked(e.choice) {
			icon, iconSt, labelSt = "◉", sGreen, sGreen
		}
		label = e.choice.Label
		detail = e.choice.Note
	case ePkgGroup:
		icon, iconSt = "▸", sAccent
		if m.pkgOpen[e.chap] {
			icon = "▾"
		}
		label, labelSt = withIcon(e.chap), sText.Bold(true)
		if e.chap == storeInstalled {
			detail = fmt.Sprintf("%d programs", m.installedCount())
			iconSt = sGreen
		} else if note := curatedNote(e.chap); note != "" {
			detail = note
		} else if m.ix != nil {
			for _, g := range m.ix.GroupCounts() {
				if g.Name == e.chap {
					detail = fmt.Sprintf("%d apps · %d terminal programs", g.Apps, g.CLI)
				}
			}
		}
	case ePkgCLI:
		icon, iconSt = "▸", sSubtle
		if m.pkgOpen[e.chap+"/cli"] {
			icon = "▾"
		}
		label, labelSt = "  Terminal programs", sSubtle
		detail = fmt.Sprintf("%d · command-line tools for this", m.storeTotal(e.chap+"/cli"))
	case ePkgMore:
		icon, iconSt, labelSt = "＋", sMauve, sMauve
		label = fmt.Sprintf("  %d more…", storeMore)
		detail = fmt.Sprintf("of %d, the most used first", m.storeTotal(e.chap))
	}

	share := 50
	if e.kind == eMine || e.kind == eSuggest {
		share = 68 // the setting's name matters more than its value here
	}
	if e.kind == eAction || e.kind == eSetting {
		share = 85 // the action is the row; its key sits at the right
	}
	if detail == "" && badge == "" {
		share = 100 // nothing else on the row: the label may use it all
	}
	labelW := min(lipgloss.Width(label), max(12, w*share/100), max(12, w-4))
	label = fit(label, labelW)
	badgeW := lipgloss.Width(badge)
	detailW := max(0, w-3-labelW-2-badgeW-1)
	detail = fitANSI(detail, detailW)

	if sel {
		if m.typing() { // the keys go to the search field: the list is not where you are
			body := " " + iconSt.Render(icon) + " " + labelSt.Underline(true).Render(label) + "  " + detailSt.Render(detail)
			pad := max(0, w-lipgloss.Width(body)-badgeW)
			return body + strings.Repeat(" ", pad) + badge
		}
		bar := lipgloss.NewStyle().Foreground(cNixLight).Background(cSelBg).Render("▌")
		row := lipgloss.NewStyle().Background(cSelBg)
		body := iconSt.Background(cSelBg).Render(icon) + row.Render(" ") +
			labelSt.Background(cSelBg).Bold(true).Render(label) + row.Render("  ") +
			detailSt.Background(cSelBg).Render(stripANSI(detail))
		pad := max(0, w-1-lipgloss.Width(body)-badgeW)
		return bar + body + row.Render(strings.Repeat(" ", pad)) + badge
	}
	body := " " + iconSt.Render(icon) + " " + labelSt.Render(label) + "  " + detailSt.Render(detail)
	pad := max(0, w-lipgloss.Width(body)-badgeW)
	return body + strings.Repeat(" ", pad) + badge
}

func (m Model) detailLines(w int) []string {
	e, ok := m.selected()
	if !ok {
		return []string{sSubtle.Render("Select something on the left.")}
	}
	var out []string
	add := func(st lipgloss.Style, s string) {
		for _, l := range wrap(s, w) {
			out = append(out, st.Render(l))
		}
	}
	gap := func() { out = append(out, "") }
	row := func(k, v string, st lipgloss.Style) {
		for i, l := range wrap(v, max(10, w-10)) {
			key := "          "
			if i == 0 {
				key = sSubtle.Render(fmt.Sprintf("%-9s ", k))
			}
			out = append(out, key+st.Render(l))
		}
	}
	// md renders Markdown help; seeAlso lists numbered links from link first+1
	// on (the ones not already marked in the text)
	md := func(s string) { out = append(out, markdown(s, w)...) }
	seeAlso := func(links []link, first int) {
		if len(links) == 0 {
			return
		}
		var ls []string
		for i := max(0, first); i < len(links); i++ {
			ls = append(ls, linkMark(i+1)+links[i].text)
		}
		if len(ls) > 0 {
			row("see also", strings.Join(ls, "  "), sAccent)
		}
		out = append(out, sSubtle.Render(fmt.Sprintf("alt+1…%d follows a link", min(9, len(links)))))
	}
	// help: the title and text of texts/<lang>/ui/… for this entry
	help := func(st lipgloss.Style) {
		title, body, links := m.entryHelp(e)
		if title != "" {
			add(st, title)
			gap()
		}
		md(body)
		if len(links) > 0 {
			gap()
			seeAlso(links, len(links))
		}
	}
	switch e.kind {
	case eConfig:
		c := e.cfg
		add(sBold, c.Name)
		gap()
		row("from", c.From, sText)
		row("created", c.Created.Format("2006-01-02"), sText)
		row("folder", c.Dir, sSubtle)
		if c.Deployed != nil {
			row("deployed", c.Deployed.When.Local().Format("2006-01-02 15:04")+" · version "+c.Deployed.Version, sGreen)
		} else {
			row("deployed", "never", sSubtle)
		}
		gap()
		out = append(out, keyHint("enter", "work on this configuration"))
	case eInspectNew:
		help(sBold)
		gap()
		out = append(out, keyHint("enter", "choose a configuration"))
	case eNewSystem, eNewClean, eNewCopy:
		help(sMauve.Bold(true))
	case eSoftware:
		help(sPeach.Bold(true))
		gap()
		out = append(out, keyHint("enter", "open")+"  "+keyHint("space", "install/remove"))
	case eCat:
		add(sBold, e.cat.Name)
		add(sSubtle, e.cat.Desc)
		gap()
		row("options", fmt.Sprintf("%d in %d groups", e.cat.Count, len(e.cat.Groups)), sText)
		row("set", fmt.Sprintf("%d in this configuration", m.catSet[e.cat]), sGreen)
		gap()
		out = append(out, keyHint("enter", "open"))
	case eGroup:
		add(sBold, e.group.Key)
		if e.group.Title != "" {
			add(sText, e.group.Title)
		}
		gap()
		row("options", fmt.Sprintf("%d", len(e.group.Opts)), sText)
		for _, o := range e.group.Opts {
			if b, ok := m.cur[o.Name]; ok {
				out = append(out, sGreen.Render("✓ ")+sText.Render(fit(strings.TrimPrefix(o.Name, e.group.Key+".")+" = "+strings.Join(strings.Fields(b.Value), " "), w-2)))
			}
		}
	case eChap:
		set, pend := m.mineCounts()
		add(sBold, e.chap)
		if e.cat != nil {
			add(sSubtle, e.cat.Desc)
		}
		gap()
		row("yours", fmt.Sprintf("%d settings in your configuration", set[e.chap]), sGreen)
		if pend[e.chap] > 0 {
			row("pending", fmt.Sprintf("%d changes not saved yet", pend[e.chap]), sYellow)
		}
		if e.cat != nil {
			row("all", fmt.Sprintf("%d settings exist in this chapter", e.cat.Count), sSubtle)
		}
		gap()
		out = append(out, keyHint("enter", "open or close")+"  "+keyHint("←", "close"))
	case eRegion:
		row("now", m.regionNow(), sGreen)
		gap()
		help(sBold)
		gap()
		out = append(out, keyHint("enter", "choose a combination"))
	case eAddItem:
		c, ok := collectionOf(e.short)
		if !ok {
			break
		}
		help(sBold)
		gap()
		row("name", c.rule, sText)
		row("example", c.example, sPeach)
		if names := m.itemNames(c); len(names) > 0 {
			row("yours", strings.Join(names, ", "), sGreen)
		} else {
			row("yours", "none in this configuration yet", sSubtle)
		}
		row("NixOS", c.prefix+".<name>", sSubtle)
		gap()
		add(sSubtle, "Nothing changes on the machine until you save ("+m.cmdKey("s")+") and apply it to the machine (A).")
		gap()
		out = append(out, keyHint("enter", "choose a name"))
	case eHist:
		if e.act < len(m.hist) {
			title, ls := m.histDetail(m.hist[e.act], w)
			add(sBold, title)
			gap()
			for _, l := range ls {
				switch {
				case strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++"):
					add(sGreen, l)
				case strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "---"):
					add(sRed, l)
				default:
					add(sText, l)
				}
			}
		}
	case eColl, eCollNew, eCollGo, eCollOffer, eCollItem, eCollSave, eCollNote:
		if title, ls, ok := m.collDetail(e); ok {
			add(sBold, title)
			gap()
			for _, l := range ls {
				add(sText, l)
			}
		}
	case eSetting:
		title, ls := m.settingHelp(e.short)
		add(sBold, title)
		gap()
		for _, l := range ls {
			add(sText, l)
			gap()
		}
	case eAction:
		if e.act < len(m.palette) {
			a := m.palette[e.act]
			add(sBold, a.label)
			gap()
			if a.explain != "" {
				add(sText, a.explain)
				gap()
				add(sSubtle, "Enter: choose this. It asks once more before anything happens.")
				break
			}
			keys := []string{a.key}
			for _, k := range a.alt {
				if strings.TrimSpace(k) != "" {
					keys = append(keys, k)
				}
			}
			row("key", strings.Join(keys, " · "), sAccent)
			gap()
			add(sSubtle, "Enter runs it on the screen you came from. Next time you can press the key there instead.")
		}
	case eAppAll:
		help(sBold)
		gap()
		out = append(out, keyHint("enter", "search"))
	case eAddIn:
		help(sBold)
	case eOpt, eMine, eSuggest:
		o := e.opt
		add(sBold, o.Name)
		out = append(out, softPill(fit(o.Type, w-4), cMauve))
		gap()
		if b, ok := optindex.BlockOf(o.Name); ok {
			add(sRed.Bold(true), "⛔ "+b.Explain())
			gap()
		} else if m.ox != nil {
			if warn := m.ox.SecretWarning(o); warn != "" {
				add(sRed.Bold(true), "⚠ "+warn)
				gap()
			}
		}
		ex := o.Explain()
		if e.base.Name != "" {
			ex = e.base.Explain()
		}
		if ex.Written {
			_, body, links := m.entryHelp(e)
			add(sAccent, "In plain words")
			md(body)
			gap()
			if ex.Example != "" {
				row("example", strings.Trim(ex.Example, "`"), sPeach)
			}
			seeAlso(links, len(links)-len(ex.Related))
			gap()
			add(sSubtle, "NixOS says: "+o.Desc)
		} else {
			add(sText, ex.Text)
			gap()
			add(sSubtle, "NixOS says: "+o.Desc)
		}
		gap()
		if o.Default != "" {
			row("default", o.Default, sSubtle)
		}
		if b, ok := m.cur[o.Name]; ok {
			row("yours", fmt.Sprintf("%s  (line %d, %s)", app.CleanText(strings.Join(strings.Fields(b.Value), " ")), b.Line, b.Kind), sGreen)
		} else {
			row("yours", "not set · the default applies", sSubtle)
		}
		if w, ok := m.wins[o.Name]; ok && w.Found {
			_, yours := m.cur[o.Name]
			for i, l := range strings.Split(m.a.DescribeWinner(w, yours), "\n") {
				if i == 0 {
					row("effective", strings.TrimPrefix(l, "Effective: "), sAccent)
				} else {
					row("", l, sRed.Bold(true))
				}
			}
		} else if m.view == vOpts && m.wins == nil && !strings.ContainsAny(o.Name, "<*") {
			row("effective", "asking NixOS…", sSubtle)
		}
		if o.Advanced() {
			gap()
			add(sPeach, "Advanced: a wrong value can make the machine unbootable or lock you out. Try it with V (VM) before deploying.")
		}
		if strings.HasPrefix(o.Source, "yours:") {
			add(sMauve, "Declared by your own module "+strings.TrimPrefix(o.Source, "yours:"))
		}
		if c, ok := m.optCh[o.Name]; ok {
			if c.Unset {
				row("pending", "remove (back to the default)", sYellow)
			} else {
				row("pending", nixexpr.Value(c.Value), sYellow)
			}
		}
		gap()
		if o.Type == "boolean" || o.Type == "null or boolean" {
			out = append(out, keyHint("space", "toggle")+"  "+keyHint("d", "default"))
		} else {
			out = append(out, keyHint("enter", "edit")+"  "+keyHint("d", "default"))
		}
	case eAspect:
		vals := m.localeVals(nil)
		if e.short == "presets" {
			add(sBold, "Ready-made combinations")
			add(sText, "Language and all formats in one go, e.g. English with European formats.")
			gap()
			row("now", m.regionNow(), sGreen)
		} else {
			a := aspectOf(e.short)
			add(sBold, a.label)
			add(sText, a.about)
			gap()
			now, _ := m.outcome(e.short, vals)
			row("now", now, sGreen)
			if src := m.regionSource(e.short, vals); src != "" {
				row("set by", src, sSubtle)
			}
			if timeAspects[e.short] {
				add(sSubtle, "LC_TIME decides clock, dates, years, week start and names together; gennix keeps the others where a locale allows it.")
			}
		}
		if e.short != "tz" {
			gap()
			out = append(out, m.regionOverview(w, nil, e.short)...)
		}
		gap()
		add(sSubtle, regionFooter)
		gap()
		out = append(out, keyHint("enter", "choose"))
	case eChoice:
		if k, ok := strings.CutPrefix(m.pickOpt.Name, regionPick); ok {
			over := map[string]string{}
			switch c := e.choice.Value.(type) {
			case regionChoice:
				for _, x := range aspectOf(c.key).lc {
					over[x] = c.loc
				}
			case regionProfile:
				over["LANG"] = c.Lang
				for _, x := range lcKeys {
					over[x] = c.Formats
					if c.Formats == "" {
						over[x] = c.Lang
					}
				}
			}
			add(sAccent, e.choice.Label)
			if e.choice.Note != "" {
				add(sText, e.choice.Note)
			}
			gap()
			add(sSubtle, "With this choice (changes in yellow):")
			out = append(out, m.regionOverview(w, over, k)...)
			gap()
			add(sSubtle, regionFooter)
			gap()
			out = append(out, keyHint("enter", "choose this"))
			break
		}
		add(sBold, m.pickOpt.Name)
		gap()
		add(sAccent, e.choice.Label)
		if e.choice.Note != "" {
			add(sText, e.choice.Note)
		}
		gap()
		if cur := m.pickCurrent(); len(cur) > 0 {
			row("now", strings.Join(cur, ", "), sGreen)
		} else {
			row("now", "not set · the default applies", sSubtle)
		}
		if _, body, links := m.entryHelp(e); body != "" {
			gap()
			md(body)
			seeAlso(links, len(links))
		}
		gap()
		if m.pickMode != pickOne {
			out = append(out, keyHint("enter", "add or remove"))
		} else {
			out = append(out, keyHint("enter", "choose this"))
		}
	case ePkgGroup, ePkgCLI, ePkgMore:
		add(sBold, e.chap)
		gap()
		help(sBold)
		gap()
		out = append(out, keyHint("enter", "open or close")+"  "+keyHint("space", "install"))
	case ePkg:
		p := e.pkg
		add(sBold, p.Attr)
		out = append(out, softPill(p.Version, cPeach))
		gap()
		if m.ix != nil {
			if info, ok := m.ix.Info(p.Attr); ok {
				if info.Blurb != "" {
					add(sAccent, "In plain words")
					add(sText, info.Blurb)
					gap()
				}
				row("kind", kindWords[info.Kind], sText)
				row("group", info.Group, sText)
				row("used by", popularity(info.Score), sGreen)
				if info.Favorite {
					row("★", "a gennix favorite: well known and widely used", sYellow)
				}
				gap()
				add(sSubtle, "nixpkgs says:")
			}
		}
		desc := p.Desc
		if desc == "" {
			desc = "(no description)"
		}
		add(sText, desc)
		if p.Homepage != "" {
			gap()
			add(sAccent.Underline(true), p.Homepage)
		}
		gap()
		state, st := "not installed", sSubtle
		if m.isInstalled(p.Attr) {
			state, st = "installed", sGreen
			if by := m.installedBy(p.Attr); by != "" && !slices.Contains(m.installed, p.Attr) {
				state = "installed by " + by
			}
		}
		if m.pkgPending(p.Attr) {
			state, st = state+" (pending)", sYellow
		}
		row("status", state, st)
		if a, ok := m.appOf(p.Attr); ok && m.view != vApp {
			gap()
			add(sAccent, "NixOS can also set it up")
			for _, md := range a.Modules {
				if md.Enable != "" {
					v, _ := m.effective(optindex.Option{Name: md.Enable})
					if _, ok := optindex.BlockOf(md.Enable); ok {
						row(md.Enable, "turned off in gennix for security (it needs a plain-text secret)", sRed)
						continue
					}
					row(md.Enable, map[bool]string{true: "on", false: "off"}[strings.TrimSpace(v) == "true"], sText)
				}
			}
			add(sSubtle, fmt.Sprintf("%d settings · enter opens them", m.appSettingsCount(a)))
		}
		gap()
		out = append(out, keyHint("space", "install/remove"))
	}
	return out
}

func (m Model) lowerLines(w, h int) []string {
	var lines []string
	// the buttons of this panel, always on top: tab reaches them
	if m.busy == "" {
		if b := m.buttonLine(); b != "" {
			lines = append(lines, b, "")
		}
	}
	add := func(st lipgloss.Style, s string) {
		for _, l := range wrap(s, w) {
			lines = append(lines, st.Render(l))
		}
	}
	addDiff := func(l string) {
		switch {
		case strings.HasPrefix(l, "+ "):
			lines = append(lines, lipgloss.NewStyle().Foreground(cGreen).Render(fit(l, w)))
		case strings.HasPrefix(l, "- "):
			lines = append(lines, lipgloss.NewStyle().Foreground(cRed).Render(fit(l, w)))
		case strings.HasPrefix(l, "──"):
			lines = append(lines, sMauve.Render(fit(strings.TrimPrefix(l, "── "), w)))
		case strings.HasPrefix(l, "• "):
			lines = append(lines, sYellow.Render("●")+sText.Render(fit(strings.TrimPrefix(l, "•"), w-1)))
		case strings.HasPrefix(l, "✓"):
			add(sGreen.Bold(true), l)
		default:
			lines = append(lines, sSubtle.Render(fit(l, w)))
		}
	}
	switch {
	case m.busy != "":
		lines = append(lines, sMauve.Render(spinFrame[m.spin%len(spinFrame)]+" ")+sText.Render(m.busy)+
			sSubtle.Render(fmt.Sprintf("  %.0fs", time.Since(m.busyStart).Seconds())))
	case m.pendingCount() > 0:
		if m.previewErr != "" {
			add(sRed.Bold(true), "✗ "+m.previewErr)
			lines = append(lines, "")
		}
		for _, l := range strings.Split(strings.TrimRight(m.preview, "\n"), "\n") {
			addDiff(l)
		}
	case m.result != "":
		for i, l := range strings.Split(strings.TrimRight(m.result, "\n"), "\n") {
			if i == 0 && !m.resultOK {
				add(sRed.Bold(true), "✗ "+l)
				continue
			}
			if m.resultOK {
				addDiff(l)
			} else {
				add(sRed, l)
			}
		}
	default:
		add(sText, "Nothing pending.")
		lines = append(lines, "")
		add(sSubtle, "Changes you make wait here, with what they change in your files. Save (s) keeps them as a checked version; apply to this machine (A) makes it run.")
		if title, cmd := m.updateDue(); cmd != "" {
			lines = append(lines, "")
			add(sAccent, title)
			if m.canUpdate() {
				add(sText, "1. Press U (or run "+cmd+" in a terminal).")
			} else {
				add(sText, "1. First make this machine run your saved configuration (A), then press U (or run "+cmd+" in a terminal).")
			}
			add(sText, "2. It checks your configuration with the new NixOS first and changes nothing until you say yes.")
			add(sText, "3. Then it goes like deploying: root rights are asked for, the new system runs on trial, and without your OK it goes back by itself.")
		}
	}
	off := min(m.lowOff, max(0, len(lines)-h))
	return lines[off:]
}

func (m Model) footer() string {
	var line1 string
	switch {
	case m.editing && m.promptKind == "source":
		return sBold.Render(" Which configuration? › ") + m.input.View() + "\n " + keyHint("enter", "read it") + "  " + keyHint("esc", "cancel") + sSubtle.Render("   e.g. /etc/nixos, ~/Downloads/configuration.nix, github:owner/repo")
	case m.editing && m.promptKind == "trust":
		return sBold.Render(" Allow checking "+m.a.ConfigName+"? Its Nix code runs with your permissions. Read it first (esc, then I). Type yes › ") + m.input.View() + "\n " + keyHint("enter", "allow") + "  " + keyHint("esc", "cancel") + sSubtle.Render("   from "+m.a.Untrusted)
	case m.editing && strings.HasPrefix(m.promptKind, "add:"):
		return sSubtle.Render(" typing in the panel at the top right") + "\n " + keyHint("enter", "add") + "  " + keyHint("esc", "cancel")
	case m.editing && strings.HasPrefix(m.promptKind, "color:"):
		return sBold.Render(" "+strings.TrimPrefix(m.promptKind, "color:")+" › ") + m.input.View() + "\n " + keyHint("enter", "save") + "  " + keyHint("esc", "cancel") + sSubtle.Render("   one color for both backgrounds, or light and dark")
	case m.editing && m.promptKind == "savemsg":
		return sBold.Render(" What did you change? › ") + m.input.View() + "\n " + keyHint("enter", "check and save") + "  " + keyHint("esc", "cancel") + sSubtle.Render("   the files are listed on the right")
	case m.editing && m.promptKind == "collname":
		return sBold.Render(" Name of the collection › ") + m.input.View() + "\n " + keyHint("enter", "next") + "  " + keyHint("esc", "cancel")
	case m.editing && m.promptKind == "colldesc":
		return sBold.Render(" What is it for? › ") + m.input.View() + "\n " + keyHint("enter", "save") + "  " + keyHint("esc", "cancel") + sSubtle.Render("   may stay empty")
	case m.editing && m.promptKind == "adoptname":
		return sBold.Render(" Name for your copy › ") + m.input.View() + "\n " + keyHint("enter", "adopt") + "  " + keyHint("esc", "cancel") + sSubtle.Render("   nothing on your system changes")
	case m.view == vReport:
		return m.reportFooter()
	case m.editing && m.newFrom != "":
		line1 = sBold.Render(" Name of the new configuration › ") + m.input.View()
		return line1 + "\n" + " " + keyHint("enter", "create") + "  " + keyHint("esc", "cancel") + sSubtle.Render("   lowercase letters, digits, . _ -")
	case m.editing:
		return sSubtle.Render(" typing in the panel at the top right") + "\n " + keyHint("enter", "confirm") + "  " + keyHint("esc", "cancel")
	case m.status != "":
		line1 = m.statusSt.Render(fit(" "+m.status, m.width))
	}
	hints := m.footerHints()
	// which gennix this is, at the bottom right
	ver := sSubtle.Render(buildinfo.String() + " ")
	keys := " "
	for _, h := range hints {
		if lipgloss.Width(keys)+lipgloss.Width(h)+2+lipgloss.Width(ver) > m.width {
			break
		}
		keys += h + "  "
	}
	if pad := m.width - lipgloss.Width(keys) - lipgloss.Width(ver); pad > 0 {
		keys += strings.Repeat(" ", pad) + ver
	}
	return line1 + "\n" + keys
}
