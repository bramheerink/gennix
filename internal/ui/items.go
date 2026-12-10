package ui

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"gennix/internal/app"
	"gennix/internal/optindex"
)

// Settings "per item": users, groups, mounted drives, network interfaces,
// websites, … NixOS describes them as users.users.<name>.isNormalUser; you
// first choose a name, then set the item's settings. "＋ add a user" asks for
// the name, checks it, and opens the item with its common settings first.

type collection struct {
	prefix  string // users.users
	noun    string // user
	chapter string
	name    *regexp.Regexp
	rule    string // what a name looks like, in words
	example string
	text    string // texts/<lang>/ui/<text>.md: what the item is, for the detail panel
	// preset: changes every new item needs (a user must be a normal user)
	preset func(base string) []app.Change
	// after: what to do once it is deployed
	after func(name string) string
}

var (
	loginName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	plainName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	mountPath = regexp.MustCompile(`^/[^\s"]*$`)
)

var itemSets = []collection{ // (not the collections of docs/COLLECTIONS.md)
	{prefix: "users.users", noun: "user", chapter: "Users & Security", name: loginName,
		rule: "lowercase letters, digits, - and _, starting with a letter", example: "anna",
		text: "add-user",
		preset: func(base string) []app.Change {
			return []app.Change{{Option: base + ".isNormalUser", Value: true}}
		},
		after: func(name string) string {
			return "deploying (A) asks for " + name + "'s password"
		}},
	{prefix: "users.groups", noun: "group", chapter: "Users & Security", name: loginName,
		rule: "lowercase letters, digits, - and _", example: "family",
		text: "add-group"},
	{prefix: "fileSystems", noun: "mounted drive or share", chapter: "System & Boot", name: mountPath,
		rule: "the folder it appears in, starting with /", example: "/mnt/data",
		text: "add-drive"},
	{prefix: "networking.interfaces", noun: "network interface", chapter: "Networking", name: plainName,
		rule: "the interface name, e.g. from ip link", example: "enp0s31f6",
		text: "add-interface"},
	{prefix: "networking.wireguard.interfaces", noun: "WireGuard tunnel", chapter: "Networking", name: plainName,
		rule: "a short name for the tunnel", example: "wg0",
		text: "add-wireguard"},
	{prefix: "services.nginx.virtualHosts", noun: "website (nginx)", chapter: "Web Servers", name: regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}$`),
		rule: "the site's host name", example: "photos.example.org",
		text: "add-website"},
}

// itemSegment writes a name as an option path segment ("/mnt/data" needs quotes).
func itemSegment(name string) string {
	if regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_'-]*$`).MatchString(name) {
		return name
	}
	return `"` + name + `"`
}

// collectionsIn: the collections of a chapter this NixOS version has.
func (m *Model) collectionsIn(chap string) []collection {
	var out []collection
	for _, c := range itemSets {
		if c.chapter != chap || m.ox == nil {
			continue
		}
		if len(m.itemOptions(c.prefix)) > 0 {
			out = append(out, c)
		}
	}
	return out
}

func collectionOf(prefix string) (collection, bool) {
	for _, c := range itemSets {
		if c.prefix == prefix {
			return c, true
		}
	}
	return collection{}, false
}

// itemOptions: the catalogue's options of one item (users.users.<name>.*).
func (m *Model) itemOptions(prefix string) []optindex.Option {
	var out []optindex.Option
	for _, p := range []string{prefix + ".<name>.", prefix + ".*."} {
		for _, o := range m.ox.Opts {
			if strings.HasPrefix(o.Name, p) && !strings.ContainsAny(strings.TrimPrefix(o.Name, p), "<*") {
				out = append(out, o)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return out
}

// startAddItem asks for the name of a new item.
func (m *Model) startAddItem(c collection) {
	m.promptKind = "add:" + c.prefix
	m.editing = true
	m.input.Placeholder = "e.g. " + c.example
	m.input.SetValue("")
	m.input.Focus()
}

// checkItemName says what is wrong with a new item's name, if anything.
func (m *Model) checkItemName(c collection, name string) string {
	if !c.name.MatchString(name) {
		return fmt.Sprintf("%q is not a valid name: %s", name, c.rule)
	}
	base := c.prefix + "." + itemSegment(name)
	for k := range m.cur {
		if strings.HasPrefix(k, base+".") {
			return fmt.Sprintf("%s %s is already in your configuration", c.noun, name)
		}
	}
	if c.prefix == "users.users" || c.prefix == "users.groups" {
		file := map[string]string{"users.users": "/etc/passwd", "users.groups": "/etc/group"}[c.prefix]
		if b, err := os.ReadFile(file); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if strings.HasPrefix(l, name+":") {
					return fmt.Sprintf("%s already exists on this machine (a system %s)", name, c.noun)
				}
			}
		}
	}
	return ""
}

// addItem creates the item and opens its settings.
func (m *Model) addItem(c collection, name string) {
	if why := m.checkItemName(c, name); why != "" {
		m.setStatus(stErr, why)
		return
	}
	base := c.prefix + "." + itemSegment(name)
	if c.prefix == "users.users" {
		m.newUsers = append(m.newUsers, name)
	}
	if c.preset != nil {
		for _, ch := range c.preset(base) {
			ch := ch
			m.setPending(ch.Option, &ch)
		}
	}
	m.openItem(c, name)
	msg := fmt.Sprintf("New %s %s: set it up below; %s saves", c.noun, name, m.cmdKey("s"))
	if c.after != nil {
		msg += " · " + c.after(name)
	}
	m.setStatus(stOK, msg)
}

func (m *Model) openItem(c collection, name string) {
	m.open(vItem, nil, nil)
	m.itemPrefix, m.itemName = c.prefix, name
	m.rebuild()
}

// buildItem lists an item's settings: commonly changed ones (with a plain
// explanation) first, then by how often people use them.
func (m *Model) buildItem() {
	base := m.itemPrefix + "." + itemSegment(m.itemName)
	opts := m.itemOptions(m.itemPrefix)
	optindex.ByUsage(opts)
	sort.SliceStable(opts, func(i, j int) bool {
		return opts[i].Explain().Written && !opts[j].Explain().Written
	})
	for _, o := range opts {
		rest := o.Name[strings.Index(o.Name, ">.")+2:]
		if !strings.Contains(o.Name, "<") {
			rest = o.Name[strings.Index(o.Name, "*.")+2:]
		}
		c := o
		c.Name = base + "." + rest
		if m.visible(c) {
			m.entries = append(m.entries, entry{kind: eOpt, opt: c, short: rest})
		}
	}
}

// itemNames: the items of a collection in your configuration (alice, bob).
func (m *Model) itemNames(c collection) []string {
	seen := map[string]bool{}
	var out []string
	for k := range m.cur {
		rest, ok := strings.CutPrefix(k, c.prefix+".")
		if !ok {
			continue
		}
		var name string
		if strings.HasPrefix(rest, `"`) {
			if i := strings.Index(rest[1:], `"`); i >= 0 {
				name = rest[1 : i+1]
			}
		} else if i := strings.Index(rest, "."); i > 0 {
			name = rest[:i]
		}
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
