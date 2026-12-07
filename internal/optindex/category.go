package optindex

import (
	"fmt"
	"sort"
	"strings"
)

// Category is a user-oriented grouping of the NixOS options. It is based on
// NixOS' own module tree (where an option is declared), with a few prefixes
// deliberately moved where that is more logical for a user (e.g. PipeWire under
// Sound instead of Desktop).
type Category struct {
	Name, Desc string
	Groups     []*Group
	Count      int
}

// Group bundles options that share a prefix, e.g. services.openssh.
type Group struct {
	Key   string // e.g. services.openssh
	Title string // short explanation, taken from <key>.enable
	Opts  []Option
}

var categoryOrder = []struct{ name, desc string }{
	{"Your Modules", "Options declared by your own configuration files"},
	{"System & Boot", "Boot loader, kernel, systemd, storage, swap, power management"},
	{"Hardware", "Graphics, Bluetooth, printers, firmware, sensors"},
	{"Networking", "Hostname, Wi-Fi, firewall, DNS, network interfaces"},
	{"Network Services", "SSH, VPN, Tailscale, DNS servers, proxies"},
	{"Desktop & Graphics", "Desktop environment, login screen, X11/Wayland, fonts"},
	{"Sound & Media", "PipeWire, PulseAudio, video, streaming, torrents"},
	{"Language, Time & Keyboard", "Time zone, language and region, keyboard layout, console"},
	{"Users & Security", "Users, groups, sudo, polkit, security services"},
	{"Program settings", "Extra setup for some programs: Steam, Firefox, zsh, git, … (installing is in Software)"},
	{"Environment & Shell", "Environment variables, shells, system-wide settings"},
	{"Virtualization & Containers", "Docker, Podman, libvirt, VMs, containers"},
	{"Nix & Package Management", "Nix settings, garbage collection, unfree software"},
	{"File Sharing", "NFS, Samba, Syncthing, network storage"},
	{"Backup", "Backup tools and services"},
	{"Web Servers", "nginx, Apache, Caddy, …"},
	{"Web Applications", "Self-hosting: Nextcloud, Gitea, Immich, …"},
	{"Databases", "PostgreSQL, MySQL, Redis, …"},
	{"Monitoring & Logging", "Prometheus, Grafana, logging, tracing"},
	{"Mail", "Mail servers and services"},
	{"Chat & Communication", "Matrix and related services"},
	{"Development", "CI, development tools, editors"},
	{"Servers & Clusters", "Kubernetes, scheduling, message queues, compute clusters"},
	{"Home Automation", "Home Assistant, Zigbee, …"},
	{"Games", "Game servers"},
	{"Other", "Everything that does not fit elsewhere"},
	// the Home Manager layer (per-user settings)
	{"Your Programs", "Programs set up for you: git, shells, editors, browsers, terminals, …"},
	{"Your Services", "Background services that run as you"},
	{"Home & Files", "Your packages, dotfiles, environment variables and session"},
	{"Look & Desktop", "GTK/Qt themes, fonts, cursor, desktop settings, Wayland/X11 session"},
	{"Other (Home)", "Other Home Manager settings"},
}

var prefixCategory = map[string]string{
	"users": "Users & Security", "security": "Users & Security",
	"nix": "Nix & Package Management", "nixpkgs": "Nix & Package Management",
	"i18n": "Language, Time & Keyboard", "time": "Language, Time & Keyboard",
	"console": "Language, Time & Keyboard", "location": "Language, Time & Keyboard",
	"networking": "Networking",
	"boot":       "System & Boot", "system": "System & Boot", "systemd": "System & Boot",
	"zramSwap": "System & Boot", "swapDevices": "System & Boot",
	"fileSystems": "System & Boot", "powerManagement": "System & Boot",
	"hardware": "Hardware",
	"fonts":    "Desktop & Graphics", "xdg": "Desktop & Graphics", "qt": "Desktop & Graphics", "gtk": "Desktop & Graphics",
	"environment":    "Environment & Shell",
	"virtualisation": "Virtualization & Containers", "containers": "Virtualization & Containers",
	"programs": "Program settings",
	"sound":    "Sound & Media",
}

// exceptions at the service level
var servicePrefix = map[string]string{
	"services.pipewire": "Sound & Media", "services.pulseaudio": "Sound & Media",
	"services.xserver": "Desktop & Graphics", "services.printing": "Hardware",
}

var serviceDir = map[string]string{
	"x11": "Desktop & Graphics", "desktops": "Desktop & Graphics", "display-managers": "Desktop & Graphics",
	"desktop-managers": "Desktop & Graphics", "wayland": "Desktop & Graphics", "accessibility": "Desktop & Graphics",
	"audio": "Sound & Media", "video": "Sound & Media", "torrent": "Sound & Media",
	"networking":  "Network Services",
	"web-apps":    "Web Applications",
	"web-servers": "Web Servers",
	"databases":   "Databases",
	"monitoring":  "Monitoring & Logging", "logging": "Monitoring & Logging", "tracing": "Monitoring & Logging",
	"security": "Users & Security",
	"hardware": "Hardware", "printing": "Hardware",
	"backup":      "Backup",
	"mail":        "Mail",
	"matrix":      "Chat & Communication",
	"development": "Development", "continuous-integration": "Development", "editors": "Development",
	"cluster": "Servers & Clusters", "computing": "Servers & Clusters", "scheduling": "Servers & Clusters", "amqp": "Servers & Clusters",
	"network-filesystems": "File Sharing",
	"home-automation":     "Home Automation",
	"games":               "Games",
}

// CategoryOf returns the category of an option.
func CategoryOf(o Option) string {
	if o.Source == "home" {
		switch strings.Split(o.Name, ".")[0] {
		case "programs":
			return "Your Programs"
		case "services", "systemd":
			return "Your Services"
		case "home", "xdg", "nix", "nixpkgs", "manual", "news":
			return "Home & Files"
		case "gtk", "qt", "dconf", "fonts", "wayland", "xsession", "xresources", "i18n", "editorconfig":
			return "Look & Desktop"
		}
		return "Other (Home)"
	}
	if o.Source != "" {
		return "Your Modules"
	}
	segs := strings.Split(o.Name, ".")
	if segs[0] == "services" && len(segs) > 1 {
		if c, ok := servicePrefix["services."+segs[1]]; ok {
			return c
		}
		if d := strings.Split(o.Decl, "/"); len(d) > 1 && d[0] == "services" {
			if c, ok := serviceDir[d[1]]; ok {
				return c
			}
		}
		return "Other"
	}
	if c, ok := prefixCategory[segs[0]]; ok {
		return c
	}
	switch strings.Split(o.Decl, "/")[0] {
	case "hardware":
		return "Hardware"
	case "security":
		return "Users & Security"
	case "i18n":
		return "Language, Time & Keyboard"
	case "programs":
		return "Program settings"
	case "virtualisation":
		return "Virtualization & Containers"
	case "system", "tasks", "config":
		return "System & Boot"
	}
	return "Other"
}

// GroupKey is the first two segments (services.openssh), or the first one for
// short names (zramSwap.enable -> zramSwap).
func GroupKey(name string) string {
	segs := strings.Split(name, ".")
	if len(segs) <= 2 {
		return segs[0]
	}
	return segs[0] + "." + segs[1]
}

// Categories groups all options, in a fixed, logical order.
func (ix *Index) Categories() []*Category {
	if ix.cats != nil {
		return ix.cats
	}
	byName := map[string]*Category{}
	for _, c := range categoryOrder {
		cat := &Category{Name: c.name, Desc: c.desc}
		byName[c.name] = cat
		ix.cats = append(ix.cats, cat)
	}
	groups := map[string]*Group{}
	for _, o := range ix.Opts {
		cat := byName[CategoryOf(o)]
		key := cat.Name + "\x00" + GroupKey(o.Name)
		g, ok := groups[key]
		if !ok {
			g = &Group{Key: GroupKey(o.Name)}
			groups[key] = g
			cat.Groups = append(cat.Groups, g)
		}
		g.Opts = append(g.Opts, o)
		cat.Count++
	}
	// hide categories without options (e.g. Your Modules when you declare none)
	kept := ix.cats[:0]
	for _, c := range ix.cats {
		if c.Count > 0 {
			kept = append(kept, c)
		}
	}
	ix.cats = kept
	for _, cat := range ix.cats {
		sort.Slice(cat.Groups, func(i, j int) bool { return cat.Groups[i].Key < cat.Groups[j].Key })
		for _, g := range cat.Groups {
			g.Title = groupTitle(g)
		}
	}
	return ix.cats
}

func groupTitle(g *Group) string {
	for _, o := range g.Opts {
		if o.Name == g.Key+".enable" {
			t := strings.SplitN(o.Desc, "\n", 2)[0]
			t = strings.TrimPrefix(t, "Whether to enable ")
			return strings.TrimSuffix(t, ".")
		}
	}
	return ""
}

// FindCategory looks up a category by (part of) its name or its 1-based number.
func (ix *Index) FindCategory(q string) *Category {
	cats := ix.Categories()
	var n int
	if _, err := fmt.Sscan(q, &n); err == nil && n >= 1 && n <= len(cats) {
		return cats[n-1]
	}
	q = strings.ToLower(q)
	for _, c := range cats {
		if strings.Contains(strings.ToLower(c.Name), q) {
			return c
		}
	}
	return nil
}

// FindGroup looks up a group in a category by key or 1-based number.
func (c *Category) FindGroup(q string) *Group {
	var n int
	if _, err := fmt.Sscan(q, &n); err == nil && n >= 1 && n <= len(c.Groups) {
		return c.Groups[n-1]
	}
	for _, g := range c.Groups {
		if g.Key == q || strings.HasSuffix(g.Key, "."+q) {
			return g
		}
	}
	return nil
}
