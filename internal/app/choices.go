package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gennix/internal/nixexpr"
	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
)

// ChoiceSet is what an option can be set to, for pickers, agents and checks.
type ChoiceSet struct {
	Choices []optindex.Choice
	Domain  optindex.Domain
	// Search, when set, finds choices for typed text in a list too large to
	// hold (packages); otherwise typing filters Choices.
	Search func(q string) []optindex.Choice
}

// Choices returns the values an option can take: its type's fixed values,
// shipped lists (locales, filesystem types, …), what this machine has
// (groups, users, kernel modules, network interfaces, disks, fonts), what the
// configuration defines, and packages from the catalogue. Nothing is
// downloaded and no root is needed.
func (a *App) Choices(ctx context.Context, o optindex.Option) (ChoiceSet, bool) {
	if cs, list, ok := o.Choices(); ok {
		return ChoiceSet{Choices: cs, Domain: optindex.Domain{Name: "fixed", List: list, Exhaustive: true}}, true
	}
	d, ok := o.DomainOf()
	if !ok && o.Name != "boot.kernelPackages" {
		return ChoiceSet{}, false
	}
	set := ChoiceSet{Domain: d}
	if o.Name == "boot.kernelPackages" {
		if ix, err := a.Index(ctx); err == nil {
			set.Domain = optindex.Domain{Name: "package", Exhaustive: true}
			set.Choices = kernelSets(ix)
			return set, len(set.Choices) > 0
		}
	}
	switch d.Name {
	case "package":
		ix, err := a.Index(ctx)
		if err != nil {
			return ChoiceSet{}, false
		}
		set.Choices = packageVariants(ix, o)
		set.Search = func(q string) []optindex.Choice {
			var out []optindex.Choice
			for _, p := range ix.Search(q, 100) {
				out = append(out, pkgChoice(ix, p))
			}
			return out
		}
	case "group":
		set.Choices = merge(wellKnownGroups, a.configNames("users.groups."), machineGroups())
	case "user":
		set.Choices = merge(a.configNames("users.users."), machineUsers(), []optindex.Choice{{Value: "root", Label: "root", Note: "the administrator account"}})
	case "fstype":
		set.Choices = fsTypes
	case "mount-option":
		set.Choices = mountOptions
	case "block-device":
		set.Choices = blockDevices()
	case "fs-label":
		set.Choices = dirChoices("/dev/disk/by-label", "")
	case "kernel-module":
		set.Choices = kernelModules()
	case "kernel-param":
		set.Choices = kernelParams
	case "net-iface":
		set.Choices = netInterfaces()
	case "calendar":
		set.Choices = calendars
	case "xp-feature":
		set.Choices = xpFeatures()
	case "video-driver":
		set.Choices = videoDrivers
	case "session":
		set.Choices = sessions
	case "font-family":
		set.Choices = fontFamilies()
	case "console-font":
		set.Choices = consoleFonts()
	case "dns-server":
		set.Choices = dnsServers
	case "ntp-server":
		set.Choices = ntpServers
	case "platform":
		set.Choices = platforms
	}
	if len(set.Choices) == 0 && set.Search == nil {
		return ChoiceSet{}, false
	}
	return set, true
}

// merge joins choice lists, the first occurrence of a value winning.
func merge(lists ...[]optindex.Choice) []optindex.Choice {
	seen := map[string]bool{}
	var out []optindex.Choice
	for _, l := range lists {
		for _, c := range l {
			k := strings.TrimSpace(asString(c.Value))
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, c)
		}
	}
	return out
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nixexpr.Pkg:
		return string(x)
	}
	return ""
}

// configNames lists the names defined under a prefix in the configuration,
// e.g. users.users.<name>.
func (a *App) configNames(prefix string) []optindex.Choice {
	seen := map[string]bool{}
	var out []optindex.Choice
	for path := range a.ConfigValues() {
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(rest, ".")
		name = strings.Trim(name, `"`)
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, optindex.Choice{Value: name, Label: name, Note: "defined in your configuration"})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

var pkgRefRe = regexp.MustCompile(`pkgs\.([A-Za-z0-9_'-]+)`)

// packageVariants: for an option whose default is a package, the variants of
// that program come first (postgresql_15, _16, _17 for services.postgresql.package).
func packageVariants(ix *pkgindex.Index, o optindex.Option) []optindex.Choice {
	// the default names the program (pkgs.steam), sometimes inside code
	// ("if … then pkgs.postgresql_18 else …"); else the service does
	// (services.postgresql.package)
	def := ""
	if mm := pkgRefRe.FindStringSubmatch(o.Default); mm != nil {
		def = mm[1]
	} else if segs := strings.Split(o.Name, "."); len(segs) >= 2 && segs[len(segs)-1] == "package" {
		def = segs[len(segs)-2]
	}
	if def == "" {
		return nil
	}
	fam := pkgindex.Family(def)
	var out []optindex.Choice
	for _, p := range ix.Pkgs {
		if pkgindex.IsLibrary(p.Attr) {
			continue // not ocamlPackages.postgresql for services.postgresql
		}
		if p.Attr == def || p.Attr == fam || versionOf(p.Attr, fam) {
			out = append(out, pkgChoice(ix, p))
		}
	}
	// the default first, then the newest versions (postgresql_19 before _14)
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Label == def) != (out[j].Label == def) {
			return out[i].Label == def
		}
		return out[i].Label > out[j].Label
	})
	return out
}

func pkgChoice(ix *pkgindex.Index, p pkgindex.Pkg) optindex.Choice {
	note := p.Version + "  " + p.Desc
	if info, ok := ix.Info(p.Attr); ok && info.Blurb != "" {
		note = p.Version + "  " + info.Blurb
	}
	return optindex.Choice{Value: nixexpr.Pkg(p.Attr), Label: p.Attr, Note: note}
}

// --- shipped lists ------------------------------------------------------------

func choices(pairs ...string) []optindex.Choice {
	var out []optindex.Choice
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, optindex.Choice{Value: pairs[i], Label: pairs[i], Note: pairs[i+1]})
	}
	return out
}

var wellKnownGroups = choices(
	"wheel", "administrators: may use sudo",
	"networkmanager", "may change network settings",
	"audio", "direct access to sound devices",
	"video", "access to the GPU and webcams",
	"input", "access to input devices (keyboards, mice, controllers)",
	"docker", "run Docker without sudo (amounts to root!)",
	"libvirtd", "manage virtual machines",
	"kvm", "use hardware virtualisation",
	"dialout", "serial ports (Arduino, modems)",
	"lp", "printers",
	"scanner", "scanners",
	"plugdev", "removable devices",
	"adbusers", "Android debugging (adb)",
	"wireshark", "capture network traffic",
	"render", "GPU rendering without a display",
)

var fsTypes = choices(
	"ext4", "the usual Linux filesystem", "btrfs", "snapshots and compression", "xfs", "large files, servers",
	"vfat", "FAT32: EFI boot partitions, USB sticks", "exfat", "USB sticks and SD cards", "ntfs3", "Windows disks (kernel driver)",
	"ntfs", "Windows disks (FUSE driver)", "f2fs", "flash storage", "zfs", "pools, snapshots (needs boot.zfs)", "bcachefs", "newer copy-on-write filesystem",
	"tmpfs", "in memory, gone after a reboot", "nfs", "network share (NFS)", "nfs4", "network share (NFS v4)", "cifs", "Windows/Samba share",
	"sshfs", "a folder over SSH", "squashfs", "compressed, read-only", "iso9660", "CD/DVD images", "ext3", "older ext", "ext2", "oldest ext",
	"overlay", "layered (containers)", "none", "for bind mounts",
)

var mountOptions = choices(
	"defaults", "the usual set", "noatime", "do not record read times (faster, less wear)", "relatime", "record read times sparingly",
	"nofail", "boot even when this disk is missing", "x-systemd.automount", "mount on first access", "x-systemd.device-timeout=5s", "give up waiting quickly",
	"compress=zstd", "btrfs: compress files", "discard", "SSD trim on delete", "ro", "read-only", "rw", "read-write",
	"noexec", "do not run programs from it", "nosuid", "ignore setuid bits", "nodev", "ignore device files",
	"umask=0077", "vfat: only you can read", "fmask=0077", "vfat: file permissions", "dmask=0077", "vfat: folder permissions",
	"uid=1000", "owner for vfat/ntfs", "gid=100", "group for vfat/ntfs", "x-gvfs-show", "show in the file manager",
)

var kernelParams = choices(
	"quiet", "fewer boot messages", "splash", "show the boot splash (plymouth)", "nomodeset", "basic graphics (when the screen stays black)",
	"mem_sleep_default=deep", "deeper suspend (better battery)", "i915.enable_psr=0", "Intel graphics: fix flicker",
	"amd_pstate=active", "AMD CPU power management", "nvidia-drm.modeset=1", "NVIDIA: needed for Wayland",
	"iommu=pt", "for VM passthrough", "intel_iommu=on", "Intel VT-d (VM passthrough)", "amd_iommu=on", "AMD-Vi (VM passthrough)",
	"usbcore.autosuspend=-1", "never power down USB devices", "mitigations=off", "faster, but less secure (not recommended)",
	"loglevel=3", "only show errors at boot",
)

var calendars = choices(
	"daily", "every day at midnight", "weekly", "every Monday at midnight", "monthly", "the first day of every month",
	"hourly", "every hour", "*-*-* 04:40:00", "every day at 04:40", "Mon *-*-* 03:00:00", "Mondays at 03:00",
	"Sat,Sun *-*-* 10:00:00", "weekends at 10:00", "*-*-01 02:00:00", "the 1st of every month at 02:00",
)

var videoDrivers = choices(
	"modesetting", "generic driver for most modern Intel, AMD and other GPUs", "amdgpu", "AMD Radeon (newer)", "nvidia", "NVIDIA (proprietary)",
	"nouveau", "NVIDIA (open source)", "intel", "Intel (old xf86 driver; modesetting is usually better)", "fbdev", "framebuffer fallback",
	"vesa", "very basic fallback", "ati", "AMD/ATI (older)", "radeon", "AMD Radeon (older)", "qxl", "virtual machines (SPICE)",
	"vmware", "VMware guests", "vbox", "VirtualBox guests", "displaylink", "DisplayLink USB docks", "amdgpu-pro", "AMD (proprietary)",
	"apm", "", "ark", "", "ast", "ASPEED server graphics", "chips", "", "cirrus", "", "dummy", "", "geode", "", "i128", "", "i740", "",
	"mga", "Matrox", "neomagic", "", "nested", "", "nv", "old NVIDIA", "omap", "", "openchrome", "VIA", "r128", "", "s3virge", "",
	"savage", "", "siliconmotion", "", "sis", "", "sisusb", "", "suncg6", "", "sunffb", "", "sunleo", "", "tdfx", "", "trident", "",
	"v4l", "", "voodoo", "",
)

var sessions = choices(
	"gnome", "GNOME (Wayland)", "gnome-xorg", "GNOME on X11", "plasma", "KDE Plasma (Wayland)", "plasmax11", "KDE Plasma on X11",
	"xfce", "Xfce", "hyprland", "Hyprland", "sway", "Sway", "cinnamon", "Cinnamon", "mate", "MATE", "lxqt", "LXQt", "budgie-desktop", "Budgie",
	"none+i3", "i3 window manager",
)

var dnsServers = choices(
	"1.1.1.1", "Cloudflare", "1.0.0.1", "Cloudflare (second)", "9.9.9.9", "Quad9 (blocks malware)", "149.112.112.112", "Quad9 (second)",
	"8.8.8.8", "Google", "8.8.4.4", "Google (second)", "94.140.14.14", "AdGuard (blocks ads)", "2606:4700:4700::1111", "Cloudflare (IPv6)",
)

var ntpServers = choices(
	"0.nixos.pool.ntp.org", "NixOS pool", "1.nixos.pool.ntp.org", "", "2.nixos.pool.ntp.org", "", "3.nixos.pool.ntp.org", "",
	"time.cloudflare.com", "Cloudflare", "time.google.com", "Google", "pool.ntp.org", "worldwide pool",
)

var platforms = choices(
	"x86_64-linux", "64-bit Intel/AMD PCs", "aarch64-linux", "64-bit ARM (Raspberry Pi 4/5, servers)", "i686-linux", "32-bit PCs",
	"armv7l-linux", "32-bit ARM", "riscv64-linux", "RISC-V",
)

// --- this machine -------------------------------------------------------------

var machine sync.Map // memo per source

func once(key string, f func() []optindex.Choice) []optindex.Choice {
	if v, ok := machine.Load(key); ok {
		return v.([]optindex.Choice)
	}
	v := f()
	machine.Store(key, v)
	return v
}

func machineGroups() []optindex.Choice {
	return once("groups", func() []optindex.Choice {
		var out []optindex.Choice
		readLines("/etc/group", func(l string) {
			if name, _, ok := strings.Cut(l, ":"); ok && name != "" {
				out = append(out, optindex.Choice{Value: name, Label: name, Note: "exists on this machine"})
			}
		})
		return out
	})
}

func machineUsers() []optindex.Choice {
	return once("users", func() []optindex.Choice {
		var out []optindex.Choice
		readLines("/etc/passwd", func(l string) {
			f := strings.Split(l, ":")
			if len(f) < 7 {
				return
			}
			uid, _ := strconv.Atoi(f[2])
			if uid >= 1000 && uid < 60000 {
				out = append(out, optindex.Choice{Value: f[0], Label: f[0], Note: "a user on this machine"})
			}
		})
		return out
	})
}

func netInterfaces() []optindex.Choice {
	return once("net", func() []optindex.Choice {
		entries, _ := os.ReadDir("/sys/class/net")
		var out []optindex.Choice
		for _, e := range entries {
			n := e.Name()
			note := "network interface"
			switch {
			case n == "lo":
				note = "loopback (this machine itself)"
			case strings.HasPrefix(n, "wl"):
				note = "Wi-Fi"
			case strings.HasPrefix(n, "en") || strings.HasPrefix(n, "eth"):
				note = "wired Ethernet"
			case strings.HasPrefix(n, "docker") || strings.HasPrefix(n, "virbr") || strings.HasPrefix(n, "veth"):
				note = "virtual"
			}
			out = append(out, optindex.Choice{Value: n, Label: n, Note: note})
		}
		return out
	})
}

// blockDevices: partitions by UUID (stable across reboots), described with
// lsblk (no root needed).
func blockDevices() []optindex.Choice {
	return once("disks", func() []optindex.Choice {
		out, err := exec.Command("lsblk", "-J", "-o", "PATH,UUID,FSTYPE,LABEL,SIZE,MOUNTPOINT").Output()
		var res []optindex.Choice
		if err == nil {
			var walk func(raw []byte)
			walk = func(raw []byte) {
				var list []struct {
					Path       string          `json:"path"`
					UUID       *string         `json:"uuid"`
					Fstype     *string         `json:"fstype"`
					Label      *string         `json:"label"`
					Size       string          `json:"size"`
					Mountpoint *string         `json:"mountpoint"`
					Children   json.RawMessage `json:"children"`
				}
				json.Unmarshal(raw, &list)
				for _, d := range list {
					if d.UUID != nil && *d.UUID != "" {
						note := d.Size
						if d.Fstype != nil {
							note += " " + *d.Fstype
						}
						if d.Label != nil && *d.Label != "" {
							note += " \"" + *d.Label + "\""
						}
						if d.Mountpoint != nil && *d.Mountpoint != "" {
							note += " at " + *d.Mountpoint
						}
						res = append(res, optindex.Choice{Value: "/dev/disk/by-uuid/" + *d.UUID, Label: "/dev/disk/by-uuid/" + *d.UUID, Note: strings.TrimSpace(note) + " (" + d.Path + ")"})
					}
					if len(d.Children) > 0 {
						walk(d.Children)
					}
				}
			}
			var top struct {
				Devices json.RawMessage `json:"blockdevices"`
			}
			if json.Unmarshal(out, &top) == nil {
				walk(top.Devices)
			}
		}
		if len(res) == 0 {
			res = dirChoices("/dev/disk/by-uuid", "/dev/disk/by-uuid/")
		}
		return res
	})
}

func dirChoices(dir, prefix string) []optindex.Choice {
	entries, _ := os.ReadDir(dir)
	var out []optindex.Choice
	for _, e := range entries {
		out = append(out, optindex.Choice{Value: prefix + e.Name(), Label: prefix + e.Name()})
	}
	return out
}

func kernelModules() []optindex.Choice {
	return once("kmod", func() []optindex.Choice {
		dirs, _ := filepath.Glob("/run/current-system/kernel-modules/lib/modules/*")
		seen := map[string]bool{}
		var out []optindex.Choice
		for _, d := range dirs {
			filepath.WalkDir(filepath.Join(d, "kernel"), func(p string, e os.DirEntry, err error) error {
				if err != nil || e.IsDir() {
					return nil
				}
				n := e.Name()
				if i := strings.Index(n, ".ko"); i > 0 {
					n = n[:i]
					if !seen[n] {
						seen[n] = true
						rel, _ := filepath.Rel(filepath.Join(d, "kernel"), filepath.Dir(p))
						out = append(out, optindex.Choice{Value: n, Label: n, Note: rel})
					}
				}
				return nil
			})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
		return out
	})
}

func xpFeatures() []optindex.Choice {
	return once("xp", func() []optindex.Choice {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "nix", "__dump-xp-features").Output()
		var m map[string]string
		if err != nil || json.Unmarshal(out, &m) != nil || len(m) == 0 {
			return choices("nix-command", "the new nix command line", "flakes", "flakes (needs nix-command)")
		}
		var res []optindex.Choice
		for k, v := range m {
			first, _, _ := strings.Cut(strings.TrimSpace(v), "\n")
			res = append(res, optindex.Choice{Value: k, Label: k, Note: first})
		}
		sort.Slice(res, func(i, j int) bool {
			// the two everybody uses first
			ri, rj := res[i].Label == "nix-command" || res[i].Label == "flakes", res[j].Label == "nix-command" || res[j].Label == "flakes"
			if ri != rj {
				return ri
			}
			return res[i].Label < res[j].Label
		})
		return res
	})
}

func fontFamilies() []optindex.Choice {
	return once("fonts", func() []optindex.Choice {
		out, err := exec.Command("fc-list", ":", "family").Output()
		if err != nil {
			return nil
		}
		seen := map[string]bool{}
		var res []optindex.Choice
		for _, l := range strings.Split(string(out), "\n") {
			fam, _, _ := strings.Cut(l, ",")
			if fam = strings.TrimSpace(fam); fam != "" && !seen[fam] {
				seen[fam] = true
				res = append(res, optindex.Choice{Value: fam, Label: fam, Note: "installed font"})
			}
		}
		sort.Slice(res, func(i, j int) bool { return res[i].Label < res[j].Label })
		return res
	})
}

func consoleFonts() []optindex.Choice {
	return once("consolefonts", func() []optindex.Choice {
		dirs, _ := filepath.Glob("/nix/store/*-kbd-*/share/consolefonts")
		seen := map[string]bool{}
		var res []optindex.Choice
		for _, d := range dirs {
			entries, _ := os.ReadDir(d)
			for _, e := range entries {
				n := e.Name()
				for _, ext := range []string{".psfu.gz", ".psf.gz", ".gz", ".psfu", ".psf"} {
					n = strings.TrimSuffix(n, ext)
				}
				if !seen[n] && !strings.HasPrefix(n, "README") {
					seen[n] = true
					res = append(res, optindex.Choice{Value: n, Label: n})
				}
			}
		}
		sort.Slice(res, func(i, j int) bool { return res[i].Label < res[j].Label })
		return res
	})
}

func readLines(path string, fn func(string)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fn(sc.Text())
	}
}

// packageValue turns package names given as text (CLI, agents, pickers)
// into package references for options that take packages.
func (a *App) packageValue(c Change) (any, bool) {
	ox, err := a.layerOptions(context.Background())
	if err != nil {
		return c.Value, false
	}
	o, ok := ox.Lookup(c.Option)
	if !ok {
		return c.Value, false
	}
	if d, ok := o.DomainOf(); (!ok || d.Name != "package") && o.Name != "boot.kernelPackages" {
		return c.Value, false
	}
	conv := func(v any) any {
		if s, ok := v.(string); ok {
			return nixexpr.Pkg(strings.TrimPrefix(s, "pkgs."))
		}
		return v
	}
	switch v := c.Value.(type) {
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = conv(x)
		}
		return out, true
	default:
		return conv(v), true
	}
}

// checkPackages: every package named must exist in the catalogue.
func (a *App) checkPackages(ctx context.Context, option string, v any) error {
	ix, err := a.Index(ctx)
	if err != nil {
		return err
	}
	var names []string
	switch x := v.(type) {
	case string:
		names = []string{x}
	case nixexpr.Pkg:
		names = []string{string(x)}
	case []any:
		for _, e := range x {
			names = append(names, asString(e))
		}
	default:
		return fmt.Errorf("%s takes a package name, e.g. postgresql_16", option)
	}
	for _, n := range names {
		n = strings.TrimPrefix(n, "pkgs.")
		if _, ok := ix.Lookup(n); ok {
			continue
		}
		var near []string
		for _, p := range ix.Search(n, 3) {
			near = append(near, p.Attr)
		}
		if len(near) > 0 {
			return fmt.Errorf("%q is not a package in %s; did you mean %s?", n, ix.Channel, strings.Join(near, " or "))
		}
		return fmt.Errorf("%q is not a package in %s; search with: gennix pkg search", n, ix.Channel)
	}
	return nil
}

// checkKnown: for options that only accept listed values (video drivers,
// filesystem types, …) every value must be one of them.
func (a *App) checkKnown(ctx context.Context, o optindex.Option, v any) error {
	set, ok := a.Choices(ctx, o)
	if !ok {
		return nil
	}
	var labels []string
	known := map[string]bool{}
	for _, c := range set.Choices {
		if s := asString(c.Value); s != "" {
			known[s] = true
			labels = append(labels, s)
		}
	}
	var vals []string
	switch x := v.(type) {
	case string:
		vals = []string{x}
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				vals = append(vals, s)
			}
		}
	}
	for _, s := range vals {
		if known[s] {
			continue
		}
		if near := optindex.Nearest(s, labels, 3); len(near) > 0 {
			return fmt.Errorf("%q is not a valid value for %s; did you mean %s?", s, o.Name, strings.Join(near, " or "))
		}
		return fmt.Errorf("%q is not a valid value for %s", s, o.Name)
	}
	return nil
}

// ChoicesText lists the values of an option for people and agents (CLI
// `option choices`, MCP option_choices).
func (a *App) ChoicesText(ctx context.Context, name, query string, limit int) (string, error) {
	ox, err := a.layerOptions(ctx)
	if err != nil {
		return "", err
	}
	o, ok := ox.Lookup(name)
	if !ok {
		p, ok2 := ox.LookupParent(name)
		if !ok2 {
			return "", fmt.Errorf("%q is not a known %s option", name, a.layerName())
		}
		o = optindex.Option{Name: name, Type: "string", Desc: p.Desc}
	}
	o.Name = name // the concrete name (users.users.alice.extraGroups) decides the domain
	set, ok := a.Choices(ctx, o)
	if !ok {
		return fmt.Sprintf("%s takes free input (%s); gennix knows no list of values for it.\n", name, o.Type), nil
	}
	list := set.Choices
	if query != "" {
		if set.Search != nil {
			list = set.Search(query)
		} else {
			var f []optindex.Choice
			q := strings.ToLower(query)
			for _, c := range list {
				if strings.Contains(strings.ToLower(c.Label+" "+c.Note), q) {
					f = append(f, c)
				}
			}
			list = f
		}
	}
	var b strings.Builder
	kind := "only these values are valid"
	if !set.Domain.Exhaustive {
		kind = "suggestions; other values are allowed too"
	}
	several := ""
	if set.Domain.List {
		several = ", several at once (a list)"
	}
	fmt.Fprintf(&b, "%s: %d values (%s%s)\n", name, len(list), kind, several)
	for i, c := range list {
		if i == limit {
			fmt.Fprintf(&b, "… %d more (narrow with a query)\n", len(list)-limit)
			break
		}
		if c.Note != "" {
			fmt.Fprintf(&b, "  %-32s %s\n", c.Label, c.Note)
		} else {
			fmt.Fprintf(&b, "  %s\n", c.Label)
		}
	}
	return b.String(), nil
}

// kernelSets are the kernels to choose from for boot.kernelPackages:
// linuxPackages (the default), linuxPackages_latest, linuxPackages_6_12, …
func kernelSets(ix *pkgindex.Index) []optindex.Choice {
	notes := map[string]string{
		"linuxPackages": "the default, long-term supported kernel", "linuxPackages_latest": "the newest kernel",
		"linuxPackages_zen": "tuned for desktops and games", "linuxPackages_hardened": "extra security hardening",
		"linuxPackages_xanmod_latest": "tuned for desktops", "linuxPackages_lqx": "tuned for desktops",
	}
	var out []optindex.Choice
	for _, p := range ix.Pkgs {
		set, rest, ok := strings.Cut(p.Attr, ".")
		if !ok || rest != "kernel" || !strings.HasPrefix(set, "linuxPackages") {
			continue
		}
		note := "kernel " + p.Version
		if n := notes[set]; n != "" {
			note += ": " + n
		}
		out = append(out, optindex.Choice{Value: nixexpr.Pkg(set), Label: set, Note: note})
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := notes[out[i].Label] != "", notes[out[j].Label] != ""
		if ri != rj {
			return ri // the well-known ones first
		}
		return out[i].Label > out[j].Label
	})
	return out
}

// versionOf: attr is a version of the program fam (postgresql_18,
// postgresql_18_jit), not a different thing (postgresql_jdbc).
func versionOf(attr, fam string) bool {
	rest, ok := strings.CutPrefix(attr, fam+"_")
	return ok && rest != "" && rest[0] >= '0' && rest[0] <= '9'
}
