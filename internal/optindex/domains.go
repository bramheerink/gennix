package optindex

import (
	"path"
	"strings"
)

// A Domain is the kind of value an option takes when NixOS types it as plain
// text (or a list of text): user and group names, kernel modules, network
// interfaces, … gennix resolves a domain to a list of choices from shipped
// lists, the running machine and the configuration (see app.Choices).
type Domain struct {
	Name string // e.g. "group"
	// List: the option holds several values (a list), so a picker adds and
	// removes instead of replacing.
	List bool
	// Exhaustive: only listed values are valid (video drivers, filesystem
	// types); otherwise the list is suggestions and any value may be typed.
	Exhaustive bool
}

// domainRules map option names to domains; the first match wins. Patterns
// are path.Match globs on the option name, where <name> stands for any one
// segment. Exclusions come first (database users are not system users,
// Prometheus intervals are durations, not calendar times).
var domainRules = []struct {
	patterns []string
	domain   string
}{
	{[]string{"*.database.user", "*.db.user", "*.database.username", "*.database.name"}, ""},
	{[]string{"*_interval", "*refresh_interval", "*scrape_interval"}, ""},
	{[]string{"*.extraGroups", "*.supplementaryGroups", "*.SupplementaryGroups"}, "group"},
	{[]string{"users.groups.<name>.members"}, "user"},
	{[]string{"nix.settings.trusted-users", "nix.settings.allowed-users"}, "user"},
	{[]string{"*.user", "*.owner", "*.User", "*.runAsUser", "*.autoLogin.user"}, "user"},
	{[]string{"*.group", "*.Group", "*.groups", "*.AllowGroups"}, "group"},
	{[]string{"fileSystems.<name>.fsType", "boot.supportedFilesystems", "boot.initrd.supportedFilesystems"}, "fstype"},
	{[]string{"fileSystems.<name>.options"}, "mount-option"},
	{[]string{"fileSystems.<name>.device", "swapDevices.*.device", "boot.initrd.luks.devices.<name>.device", "boot.resumeDevice"}, "block-device"},
	{[]string{"fileSystems.<name>.label", "swapDevices.*.label"}, "fs-label"},
	{[]string{"boot.kernelModules", "boot.initrd.kernelModules", "boot.initrd.availableKernelModules", "boot.blacklistedKernelModules", "boot.extraModprobeConfig"}, "kernel-module"},
	{[]string{"boot.kernelParams", "boot.initrd.kernelParams"}, "kernel-param"},
	{[]string{"networking.networkmanager.unmanaged", "*.interface", "*.interfaces", "*.Interface", "*.externalInterface", "*.internalInterfaces", "*.iface"}, "net-iface"},
	{[]string{"*.dates", "*.startAt", "*.onCalendar", "*.OnCalendar", "*.frequency"}, "calendar"},
	{[]string{"nix.settings.experimental-features"}, "xp-feature"},
	{[]string{"services.xserver.videoDrivers"}, "video-driver"},
	{[]string{"services.displayManager.defaultSession"}, "session"},
	{[]string{"fonts.fontconfig.defaultFonts.*"}, "font-family"},
	{[]string{"console.font"}, "console-font"},
	{[]string{"networking.nameservers", "services.resolved.fallbackDns"}, "dns-server"},
	{[]string{"networking.timeServers"}, "ntp-server"},
	{[]string{"nixpkgs.system", "nixpkgs.hostPlatform", "nixpkgs.buildPlatform"}, "platform"},
}

var exhaustive = map[string]bool{
	"fstype": true, "video-driver": true, "xp-feature": true, "session": true, "platform": true, "package": true,
}

// textual: types whose values are typed as text today.
func textual(t string) bool {
	t = strings.TrimPrefix(t, "null or ")
	return strings.HasPrefix(t, "string") || strings.HasPrefix(t, "list of string") ||
		strings.HasPrefix(t, "non-empty string") || strings.Contains(t, "(list of string)") ||
		strings.Contains(t, "session name") || strings.HasPrefix(t, "string or") || t == "str"
}

func isList(t string) bool {
	t = strings.TrimPrefix(t, "null or ")
	return strings.HasPrefix(t, "list of ") || strings.Contains(t, "(list of string)") || strings.Contains(t, "list of package")
}

// DomainOf says which kind of value an option takes, if gennix knows one.
func (o Option) DomainOf() (Domain, bool) {
	t := strings.TrimPrefix(o.Type, "null or ")
	if t == "package" || t == "list of package" {
		return Domain{Name: "package", List: t == "list of package", Exhaustive: true}, true
	}
	if !textual(o.Type) {
		return Domain{}, false
	}
	for _, r := range domainRules {
		for _, p := range r.patterns {
			if globName(p, o.Name) {
				if r.domain == "" {
					return Domain{}, false
				}
				return Domain{Name: r.domain, List: isList(o.Type), Exhaustive: exhaustive[r.domain]}, true
			}
		}
	}
	return Domain{}, false
}

// globName matches an option name against a pattern; <name> matches one
// segment, and a leading *. any number of segments.
func globName(pattern, name string) bool {
	if strings.HasPrefix(pattern, "*.") {
		suffix := strings.TrimPrefix(pattern, "*")
		if !strings.ContainsAny(suffix, "*<") {
			return strings.HasSuffix(name, suffix)
		}
	}
	ps, ns := strings.Split(pattern, "."), strings.Split(name, ".")
	if len(ps) != len(ns) {
		return false
	}
	for i := range ps {
		if ps[i] == "<name>" || ns[i] == "<name>" {
			continue
		}
		if ok, _ := path.Match(ps[i], ns[i]); !ok {
			return false
		}
	}
	return true
}
