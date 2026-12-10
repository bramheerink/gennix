package deploy

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Preview describes what deploying newSystem would change, without root.
type Preview struct {
	AlreadyRunning bool
	RebootKernel   bool // this deploy changes the kernel or initrd
	RebootPending  bool // an earlier deploy already changed them; the machine was not rebooted since
	BootOnly       bool // init interface or switch inhibitors changed: only "deploy for next boot" is possible
	BootOnlyWhy    string
	Added          []string // systemd units
	Removed        []string
	Changed        []string
	// installed software (environment.systemPackages): names, and
	// "name 1.2 → 1.3" for another version
	PkgAdded, PkgRemoved, PkgUpdated []string
	// DataUpgrades: services that keep data and get another version
	// ("postgresql 15.4 → 16.2"); switching back does not undo what they
	// convert on start
	DataUpgrades []string
}

func realpath(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return r
}

func sameFile(a, b string) bool {
	ra, rb := realpath(a), realpath(b)
	return ra != "" && ra == rb
}

func readTrim(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

// sysView is what the preview compares of one system.
type sysView struct {
	path                       string
	kernel, initrd             string
	bootedKernel, bootedInitrd string // the booted system's (for the running one)
	iface, inhib               string
	units                      map[string]string // unit file name → store path
	pkgs                       map[string]string // installed software: name → version
	// stores: a unit's text (or just the store paths it names, from another
	// machine), read when the unit changed; nil: read the local file
	stores     map[string]string
	inhibLines []string
	// SSH access (read on another machine only)
	sshd       bool
	rootKeys   []string
	sshPorts   []int
	permitRoot string
}

func (v *sysView) addPkg(p string) {
	base := filepath.Base(p)
	if len(base) < 34 || base[32] != '-' {
		return
	}
	name, ver := splitName(base[33:])
	if strings.HasPrefix(name, "nixos-") || strings.HasSuffix(name, "-man") || name == "" {
		return // NixOS's own tools carry its version; manual outputs follow their package
	}
	v.pkgs[name] = ver
}

// unitText is the text a unit's package versions are read from.
func (v *sysView) unitText(name string) string {
	if v.stores != nil {
		return v.stores[name]
	}
	b, _ := os.ReadFile(v.units[name])
	return string(b)
}

// localView reads a system in this machine's store.
func localView(sys string) *sysView {
	v := &sysView{path: realpath(sys), kernel: realpath(filepath.Join(sys, "kernel")), initrd: realpath(filepath.Join(sys, "initrd")),
		iface: readTrim(filepath.Join(sys, "init-interface-version")), inhib: readTrim(filepath.Join(sys, "switch-inhibitors")),
		units: map[string]string{}, pkgs: swPackages(sys)}
	dir := filepath.Join(sys, "etc", "systemd", "system")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".wants") || strings.HasSuffix(e.Name(), ".requires") || strings.HasSuffix(e.Name(), ".d") {
			continue
		}
		v.units[e.Name()] = realpath(filepath.Join(dir, e.Name()))
	}
	return v
}

// MakePreview compares newSystem with the running and the booted system of
// this machine.
func MakePreview(newSystem string) Preview {
	if sameFile(newSystem, "/run/current-system") {
		return Preview{AlreadyRunning: true}
	}
	cur := localView("/run/current-system")
	cur.bootedKernel, cur.bootedInitrd = realpath("/run/booted-system/kernel"), realpath("/run/booted-system/initrd")
	return makePreview(cur, localView(newSystem))
}

// PreviewOn compares newSystem (built here) with what runs on m.
func PreviewOn(m *Machine, newSystem string) Preview {
	if m.Remote == "" {
		return MakePreview(newSystem)
	}
	if realpath(newSystem) == m.Running {
		return Preview{AlreadyRunning: true}
	}
	return makePreview(m.cur, localView(newSystem))
}

func makePreview(cur, nw *sysView) Preview {
	var p Preview
	p.RebootKernel = cur.kernel != nw.kernel || cur.initrd != nw.initrd
	p.RebootPending = cur.bootedKernel != "" && (cur.kernel != cur.bootedKernel || cur.initrd != cur.bootedInitrd)
	if nw.iface != cur.iface {
		p.BootOnly, p.BootOnlyWhy = true, "the init system interface changed"
	}
	if nw.inhib != "" && cur.inhib != "" && nw.inhib != cur.inhib {
		p.BootOnly, p.BootOnlyWhy = true, "a component that cannot be switched live changed ("+nw.inhib+")"
	}
	for n, t := range nw.units {
		switch o, ok := cur.units[n]; {
		case !ok:
			p.Added = append(p.Added, n)
		case o != t:
			p.Changed = append(p.Changed, n)
			p.DataUpgrades = append(p.DataUpgrades, versionUpgrades(cur.unitText(n), nw.unitText(n))...)
		}
	}
	for n := range cur.units {
		if _, ok := nw.units[n]; !ok {
			p.Removed = append(p.Removed, n)
		}
	}
	p.PkgAdded, p.PkgRemoved, p.PkgUpdated = diffPackages(cur.pkgs, nw.pkgs)
	sort.Strings(p.Added)
	sort.Strings(p.Removed)
	sort.Strings(p.Changed)
	sort.Strings(p.DataUpgrades)
	p.DataUpgrades = slices.Compact(p.DataUpgrades)
	return p
}

func (p Preview) String() string {
	if p.AlreadyRunning {
		return "This exact system is already running; nothing to deploy.\n"
	}
	var b strings.Builder
	list := func(what string, names []string) {
		if len(names) == 0 {
			return
		}
		shown := names
		if len(shown) > 8 {
			shown = shown[:8]
		}
		more := ""
		if len(names) > len(shown) {
			more = fmt.Sprintf(" (+%d more)", len(names)-len(shown))
		}
		fmt.Fprintf(&b, "  %-9s %d: %s%s\n", what, len(names), strings.Join(shown, ", "), more)
	}
	b.WriteString("What changes:\n")
	list("added", p.Added)
	list("removed", p.Removed)
	list("changed", p.Changed)
	list("software +", p.PkgAdded)
	list("software -", p.PkgRemoved)
	list("updated", p.PkgUpdated)
	if len(p.Added)+len(p.Removed)+len(p.Changed)+len(p.PkgAdded)+len(p.PkgRemoved)+len(p.PkgUpdated) == 0 {
		b.WriteString("  no services or software change; other settings do (files in /etc and the like)\n")
	}
	for _, u := range p.DataUpgrades {
		fmt.Fprintf(&b, "  ! %s: it may convert its data on start, and switching back does not undo that; back up its data first\n", u)
	}
	if p.RebootKernel {
		b.WriteString("  the kernel or initrd changes: a reboot is needed for that part\n")
	}
	if p.RebootPending {
		b.WriteString("  note: an earlier deploy changed the kernel or initrd and this machine has not been rebooted since\n")
	}
	if p.BootOnly {
		fmt.Fprintf(&b, "  cannot be activated live (%s): it will be deployed for the next boot\n", p.BootOnlyWhy)
	}
	return b.String()
}

// AskKeep asks on the terminal whether to keep the trial, with a countdown.
func AskKeep(in *bufio.Reader, out io.Writer) func(time.Time) bool {
	return func(deadline time.Time) bool {
		left := time.Until(deadline) - 10*time.Second // stay ahead of the watchdog
		fmt.Fprintf(out, "\nThe new system is active on trial. Check that everything works.\n"+
			"Type \"keep\" and Enter within %d seconds to keep it; anything else, or no answer, switches back.\n> ", int(left.Seconds()))
		answer := make(chan string, 1)
		go func() {
			answer <- Ask(in)
		}()
		// Ctrl-C means no: switch back right away instead of waiting for the watchdog
		intr := make(chan os.Signal, 1)
		signal.Notify(intr, os.Interrupt)
		defer signal.Stop(intr)
		select {
		case a := <-answer:
			return a == "keep"
		case <-intr:
			fmt.Fprintln(out, "\nCtrl-C: not keeping it.")
			return false
		case <-time.After(left):
			fmt.Fprintln(out, "\nNo answer.")
			return false
		}
	}
}

// services that keep data and may convert it when their version changes
var stateful = map[string]bool{"postgresql": true, "postgresql-and-plugins": true, "mariadb-server": true, "mariadb": true, "mysql": true,
	"nextcloud": true, "gitea": true, "forgejo": true, "mastodon": true, "matrix-synapse": true, "immich": true,
	"homeassistant": true, "home-assistant": true, "paperless-ngx": true, "vaultwarden": true, "influxdb": true,
	"mongodb": true, "keycloak": true, "grafana": true, "jellyfin": true, "plex": true, "zigbee2mqtt": true}

var storeName = regexp.MustCompile(`/nix/store/[0-9a-z]{32}-([A-Za-z][A-Za-z0-9+_-]*?)-(\d[0-9A-Za-z.+_-]*)`)

// dataUpgrades compares the package versions two unit files name, for the
// services in stateful.
func dataUpgrades(oldUnit, newUnit string) []string {
	o, _ := os.ReadFile(oldUnit)
	n, _ := os.ReadFile(newUnit)
	return versionUpgrades(string(o), string(n))
}

// versionUpgrades: the same for the texts of two units.
func versionUpgrades(oldText, newText string) []string {
	versions := func(text string) map[string]string {
		m := map[string]string{}
		for _, s := range storeName.FindAllStringSubmatch(text, -1) {
			if stateful[s[1]] {
				m[s[1]] = strings.TrimRight(s[2], "/")
			}
		}
		return m
	}
	o, n := versions(oldText), versions(newText)
	var out []string
	for name, nv := range n {
		if ov, ok := o[name]; ok && ov != nv {
			out = append(out, name+" "+ov+" → "+nv)
		}
	}
	sort.Strings(out)
	return out
}

// swPackages: the software a system installs (what environment.systemPackages
// puts in its sw), name → version, read from the store without root.
func swPackages(sys string) map[string]string {
	// the sw store path itself: asked about a path inside the system,
	// nix-store answers for the whole system
	sw := realpath(filepath.Join(sys, "sw"))
	if sw == "" {
		return nil
	}
	out, err := exec.Command("nix-store", "--query", "--references", sw).Output()
	if err != nil {
		return nil
	}
	v := &sysView{pkgs: map[string]string{}}
	for _, p := range strings.Fields(string(out)) {
		v.addPkg(p)
	}
	return v.pkgs
}

var versionStart = regexp.MustCompile(`-[0-9]`)

var outputSuffix = regexp.MustCompile(`-(bin|lib|dev|doc|man|info|out|env|debug|terminfo|devdoc|devman|modules)$`)

// splitName: "htop-3.4.1" → ("htop", "3.4.1"), as Nix splits a name; an
// output's suffix is dropped ("acl-2.4.0-doc" is acl 2.4.0).
func splitName(s string) (string, string) {
	s = outputSuffix.ReplaceAllString(s, "")
	if loc := versionStart.FindStringIndex(s); loc != nil {
		return s[:loc[0]], s[loc[0]+1:]
	}
	return s, ""
}

func diffPackages(old, cur map[string]string) (added, removed, updated []string) {
	if old == nil || cur == nil {
		return nil, nil, nil // unknown is not "nothing changes"
	}
	for n, v := range cur {
		switch o, ok := old[n]; {
		case !ok:
			added = append(added, n)
		case o != v:
			updated = append(updated, n+" "+o+" → "+v)
		}
	}
	for n := range old {
		if _, ok := cur[n]; !ok {
			removed = append(removed, n)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	sort.Strings(updated)
	return added, removed, updated
}
