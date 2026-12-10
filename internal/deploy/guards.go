// Package deploy turns a verified configuration into the running system,
// without ever leaving the machine locked out or unbootable:
//
//  1. guards: checks (no root) that would catch a lockout or a non-booting machine;
//  2. preview: what will change (already running? reboot needed? which services?);
//  3. trial: activate the exact built store path with a root watchdog that
//     reverts automatically unless the user confirms within the timeout;
//  4. commit: make it the boot default.
package deploy

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"gennix/internal/nixos"
	"gennix/internal/nixsrc"
)

//go:embed facts.nix
var factsNix []byte

type FS struct {
	MountPoint string  `json:"mountPoint"`
	Device     *string `json:"device"`
	Label      *string `json:"label"`
	FSType     *string `json:"fsType"`
	NoFail     bool    `json:"nofail"`
}

type Facts struct {
	StateVersion string `json:"stateVersion"`
	HostName     string `json:"hostName"`
	HostPlatform string `json:"hostPlatform"`
	FileSystems  []FS   `json:"fileSystems"`
	SwapDevices  []FS   `json:"swapDevices"`
	Loader       struct {
		SystemdBoot bool     `json:"systemdBoot"`
		Grub        bool     `json:"grub"`
		GrubEfi     bool     `json:"grubEfi"`
		GrubDevices []string `json:"grubDevices"`
		IsContainer bool     `json:"isContainer"`
	} `json:"loader"`
	MutableUsers bool `json:"mutableUsers"`
	Sudo         bool `json:"sudo"`
	Doas         bool `json:"doas"`
	Users        map[string]struct {
		Groups   []string `json:"groups"`
		CanLogin bool     `json:"canLogin"`
	} `json:"users"`
	SSH struct {
		Enable            bool     `json:"enable"`
		PermitRootLogin   string   `json:"permitRootLogin"`
		Ports             []int    `json:"ports"`
		OpenFirewall      bool     `json:"openFirewall"`
		RootKeys          []string `json:"rootKeys"`
		RootKeyFiles      int      `json:"rootKeyFiles"`
		KeysInHome        bool     `json:"keysInHome"`
		Firewall          bool     `json:"firewall"`
		AllowedTCPPorts   []int    `json:"allowedTCPPorts"`
		TrustedInterfaces []string `json:"trustedInterfaces"`
	} `json:"ssh"`
	IntelMicrocode bool `json:"intelMicrocode"`
	AMDMicrocode   bool `json:"amdMicrocode"`
}

// ReadFacts evaluates the facts of a configuration (about 3 s, no root).
func ReadFacts(ctx context.Context, t nixos.Target) (*Facts, error) {
	out, err := nixos.RunScript(ctx, t, factsNix)
	if err != nil {
		return nil, err
	}
	var f Facts
	if err := json.Unmarshal(out, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

type Level int

const (
	OK    Level = iota
	Warn        // deploy is allowed; the user should know
	Risky       // blocked unless --advanced
	Block       // never deployed: the machine would not boot
)

type Finding struct {
	Level Level
	What  string
}

func (f Finding) String() string {
	mark := map[Level]string{OK: "✓", Warn: "!", Risky: "✗", Block: "✗"}[f.Level]
	return mark + " " + f.What
}

// Guards checks a configuration against the machine it is deployed to.
// Nothing needs root. On another machine the person who deploys is the
// administrator coming in as root over SSH (see AccessGuards), not a user of
// that machine, so the "you keep your account and sudo" checks are left out.
func Guards(f *Facts, m *Machine) []Finding {
	var out []Finding
	add := func(l Level, format string, a ...any) { out = append(out, Finding{l, fmt.Sprintf(format, a...)}) }
	currentStateVersion := m.StateVersion
	where := m.Where()

	// --- you must be able to log in and administer the machine afterwards
	name := ""
	if m.Remote == "" {
		name = me()
	}
	if name != "" && name != "root" {
		u, declared := f.Users[name]
		existsHere := m.UserExists(name)
		switch {
		case !declared && !f.MutableUsers:
			add(Risky, "your account %q is not in this configuration and users are not mutable: you would lose your account", name)
		case !declared:
			add(Warn, "your account %q is not in this configuration; it stays because users are mutable", name)
		default:
			if !u.CanLogin && !(existsHere && f.MutableUsers) {
				add(Risky, "%q has no password or SSH key in this configuration and does not exist on this machine yet: you could not log in", name)
			} else {
				add(OK, "you (%s) can still log in", name)
			}
			admin := slices.Contains(u.Groups, "wheel") && (f.Sudo || f.Doas)
			if admin {
				add(OK, "you keep admin rights (wheel + %s)", map[bool]string{true: "sudo", false: "doas"}[f.Sudo])
			} else {
				add(Risky, "%q would no longer be an administrator (not in wheel, or sudo/doas disabled): you could not fix things afterwards", name)
			}
			if !f.Sudo {
				add(Block, "sudo is disabled in this configuration, but gennix needs sudo to keep a deploy (and to deploy again later); it would always switch back")
			}
		}
	}
	for n, u := range f.Users {
		if n != name && !u.CanLogin && !(m.UserExists(n) && f.MutableUsers) {
			add(Warn, "user %q has no password or SSH key and does not exist on %s yet: that account will be locked (set a password with passwd later)", n, where)
		}
	}

	// --- the machine must be able to boot: disks, boot loader, architecture
	missing := 0
	check := func(kind string, fs FS) {
		dev := deviceFor(fs)
		if dev == "" {
			return
		}
		if !m.DeviceExists(dev) {
			missing++
			lvl := Block
			if fs.NoFail {
				lvl = Warn
			}
			what := kind
			if fs.MountPoint != "" {
				what += " " + fs.MountPoint
			}
			add(lvl, "%s: device %s does not exist on %s (it would not boot)", what, dev, where)
		}
	}
	for _, fs := range f.FileSystems {
		check("file system", fs)
	}
	for _, s := range f.SwapDevices {
		check("swap", s)
	}
	if missing == 0 {
		add(OK, "all disks and partitions exist on %s", where)
	}

	efi := m.EFI
	switch {
	case f.Loader.IsContainer:
	case f.Loader.SystemdBoot && !efi, f.Loader.Grub && f.Loader.GrubEfi && !efi:
		add(Block, "the boot loader needs EFI, but %s booted without EFI (BIOS)", where)
	case f.Loader.Grub && !f.Loader.GrubEfi && (len(f.Loader.GrubDevices) == 0 || slices.Equal(f.Loader.GrubDevices, []string{"nodev"})):
		add(Block, "GRUB (BIOS) has no disk to install to (boot.loader.grub.devices)")
	case !f.Loader.SystemdBoot && !f.Loader.Grub:
		add(Risky, "no boot loader is enabled")
	default:
		add(OK, "the boot loader matches %s (%s)", where, map[bool]string{true: "EFI", false: "BIOS"}[efi])
	}

	if want := m.Platform; want != "" && f.HostPlatform != want {
		add(Block, "the configuration is for %s, %s is %s", f.HostPlatform, where, want)
	}

	// --- stateful defaults must never change silently
	if currentStateVersion != "" && f.StateVersion != currentStateVersion {
		add(Risky, "system.stateVersion is %q, but %s uses %q: changing it can make services misread their existing data", f.StateVersion, where, currentStateVersion)
	}

	if vendor := m.CPUVendor; vendor != "" {
		if f.IntelMicrocode && vendor == "AuthenticAMD" || f.AMDMicrocode && vendor == "GenuineIntel" {
			add(Warn, "the CPU microcode setting does not match this CPU (%s); it is probably from another machine", vendor)
		}
	}
	return out
}

// Blocked reports whether findings stop the deploy; advanced allows Risky.
func Blocked(fs []Finding, advanced bool) bool {
	for _, f := range fs {
		if f.Level == Block || f.Level == Risky && !advanced {
			return true
		}
	}
	return false
}

// BootSpace warns when /boot is too small for the new kernel and initrd.
func BootSpace(newSystem string, m *Machine) *Finding {
	if m.BootFree < 0 {
		return nil
	}
	free := m.BootFree
	need := int64(0)
	for _, f := range []string{"kernel", "initrd"} {
		if p, err := filepath.EvalSymlinks(filepath.Join(newSystem, f)); err == nil {
			if fi, err := os.Stat(p); err == nil {
				need += fi.Size()
			}
		}
	}
	if need > 0 && free < 3*need {
		return &Finding{Warn, fmt.Sprintf("/boot is almost full (%d MB free, a generation needs ~%d MB); consider boot.loader.systemd-boot.configurationLimit = 10", free>>20, need>>20)}
	}
	return &Finding{OK, fmt.Sprintf("/boot has room (%d MB free)", free>>20)}
}

func deviceFor(fs FS) string {
	if fs.Device != nil && strings.HasPrefix(*fs.Device, "/dev/") {
		return *fs.Device
	}
	if (fs.Device == nil || *fs.Device == "") && fs.Label != nil && *fs.Label != "" {
		return "/dev/disk/by-label/" + *fs.Label
	}
	return ""
}

func userExists(name string) bool {
	_, err := user.Lookup(name)
	return err == nil
}

func hostPlatform() string {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64", "386": "i686", "riscv64": "riscv64"}[runtime.GOARCH]
	return arch + "-linux"
}

func cpuVendor() string {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), ":"); ok && strings.TrimSpace(k) == "vendor_id" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// CurrentStateVersion reads system.stateVersion from the running system's configuration.
func CurrentStateVersion(systemConfig string) string {
	files, err := nixsrc.Tree(systemConfig)
	if err != nil {
		return ""
	}
	for _, f := range files {
		for _, b := range f.Bindings {
			if b.Path == "system.stateVersion" && b.Kind == nixsrc.Literal {
				return strings.Trim(strings.TrimSpace(b.Value), `"`)
			}
		}
	}
	return ""
}

// RunningStateVersion is the stateVersion of the running system: recorded in
// it when gennix built it, else read from /etc/nixos (may be stale or empty).
func RunningStateVersion() string {
	if v := readTrim("/run/current-system/gennix-state-version"); v != "" {
		return v
	}
	return CurrentStateVersion(nixos.ConfigPath())
}
