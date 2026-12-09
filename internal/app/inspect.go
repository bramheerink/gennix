package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
	"gennix/internal/workspace"
)

// Inspect explains a configuration, typically someone else's, in plain
// language: what it sets up, which software, which users, which hardware it
// assumes, what to be careful with, and how it differs from yours. It only
// reads the files (nothing is evaluated, so none of its code runs).

var (
	hostRe  = regexp.MustCompile(`(?:nixosConfigurations\.)?"?([A-Za-z0-9_-]+)"?\s*=\s*[A-Za-z0-9_.]*nixosSystem\s*\{`)
	localRe = regexp.MustCompile(`\./[A-Za-z0-9_./-]+`)
)

// resolveSource turns a path or a git URL into a local directory or file.
func resolveSource(ctx context.Context, src string) (string, string, error) {
	switch {
	case strings.HasPrefix(src, "github:"):
		src = "https://github.com/" + strings.TrimPrefix(src, "github:")
		fallthrough
	case strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "git@"):
		cache, _ := os.UserCacheDir()
		dir := filepath.Join(cache, "gennix", "inspect", fmt.Sprintf("%x", sha256.Sum256([]byte(src)))[:16])
		// always the current state of the repository: never a stale copy
		os.RemoveAll(dir)
		{
			if err := workspace.Clone(ctx, src, dir); err != nil {
				os.RemoveAll(dir)
				return "", "", fmt.Errorf("could not download %s: %w", src, err)
			}
		}
		return dir, src, nil
	}
	abs, err := filepath.Abs(src)
	if err != nil {
		return "", "", err
	}
	if !fileExists(abs) {
		return "", "", fmt.Errorf("%s does not exist", src)
	}
	return abs, abs, nil
}

func moduleFile(p string) string {
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		return filepath.Join(p, "default.nix")
	}
	return p
}

// flakeHosts reads the hosts of a flake and the local modules each one uses,
// from the text (without evaluating it).
func flakeHosts(dir string) (map[string][]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "flake.nix"))
	if err != nil {
		return nil, err
	}
	src := string(b)
	hosts := map[string][]string{}
	for _, m := range hostRe.FindAllStringSubmatchIndex(src, -1) {
		name := src[m[2]:m[3]]
		// the nixosSystem { … } block, by matching braces
		depth, end := 0, len(src)
		for i := m[1] - 1; i < len(src); i++ {
			if src[i] == '{' {
				depth++
			} else if src[i] == '}' {
				if depth--; depth == 0 {
					end = i
					break
				}
			}
		}
		for _, p := range localRe.FindAllString(src[m[1]:end], -1) {
			if f := moduleFile(filepath.Join(dir, p)); fileExists(f) {
				hosts[name] = append(hosts[name], f)
			}
		}
	}
	return hosts, nil
}

// entryFiles finds the main module(s) of a configuration.
func entryFiles(dir, host string) ([]string, string, error) {
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		return []string{dir}, "", nil
	}
	if fileExists(filepath.Join(dir, "flake.nix")) {
		hosts, err := flakeHosts(dir)
		if err != nil {
			return nil, "", err
		}
		names := make([]string, 0, len(hosts))
		for n := range hosts {
			names = append(names, n)
		}
		sort.Strings(names)
		switch {
		case host != "":
			if mods, ok := hosts[host]; ok && len(mods) > 0 {
				return mods, host, nil
			}
			return nil, "", fmt.Errorf("the flake has no host %q (hosts: %s)", host, strings.Join(names, ", "))
		case len(names) == 1 && len(hosts[names[0]]) > 0:
			return hosts[names[0]], names[0], nil
		case len(names) > 1:
			return nil, "", fmt.Errorf("this flake configures %d machines; pick one with --host: %s", len(names), strings.Join(names, ", "))
		}
		return nil, "", fmt.Errorf("could not find the machines in flake.nix; point gennix at a machine's configuration file instead")
	}
	for _, n := range []string{"configuration.nix", "default.nix"} {
		if p := filepath.Join(dir, n); fileExists(p) {
			return []string{p}, "", nil
		}
	}
	return nil, "", fmt.Errorf("no configuration.nix, default.nix or flake.nix in %s", dir)
}

type inspected struct {
	files    []*nixsrc.File
	bindings map[string]nixsrc.Binding // by option path
	order    []string
	external []string
	fetches  []nixsrc.Fetch
}

func readConfig(entries []string) inspected {
	var in inspected
	in.bindings = map[string]nixsrc.Binding{}
	seen := map[string]bool{}
	for _, e := range entries {
		files, err := nixsrc.Tree(e)
		if err != nil {
			continue
		}
		for _, f := range files {
			if seen[f.Path] {
				continue
			}
			seen[f.Path] = true
			in.files = append(in.files, f)
			in.external = append(in.external, f.External...)
			in.fetches = append(in.fetches, f.Fetches...)
			for _, b := range f.Bindings {
				if _, ok := in.bindings[b.Path]; !ok {
					in.order = append(in.order, b.Path)
				}
				in.bindings[b.Path] = b
			}
		}
	}
	return in
}

func firstSentence(s string) string {
	s = strings.SplitN(strings.TrimSpace(s), "\n", 2)[0]
	if i := strings.Index(s, ". "); i > 0 {
		s = s[:i+1]
	}
	if r := []rune(s); len(r) > 100 {
		s = string(r[:99]) + "…"
	}
	return s
}

// Inspect explains the configuration at src (a directory, a file, or a git
// URL such as github:owner/repo) and compares it with the selected one.
func (a *App) Inspect(ctx context.Context, src, host string) (string, error) {
	dir, label, err := resolveSource(ctx, src)
	if err != nil {
		return "", err
	}
	entries, host, err := entryFiles(dir, host)
	if err != nil {
		return "", err
	}
	in := readConfig(entries)
	ox, err := a.Options(ctx)
	if err != nil {
		return "", err
	}
	ix, _ := a.Index(ctx)

	var b strings.Builder
	kind := "a NixOS configuration"
	if fileExists(filepath.Join(dir, "flake.nix")) {
		kind = "a flake"
	}
	fmt.Fprintf(&b, "%s\n", label)
	if host != "" {
		fmt.Fprintf(&b, "%s, machine %q · %d files read · nothing was run\n", kind, host, len(in.files))
	} else {
		fmt.Fprintf(&b, "%s · %d files read · nothing was run\n", kind, len(in.files))
	}

	// 1. what it sets up, per category
	type item struct{ cat, line string }
	var items []item
	var pkgs []string
	users := map[string][]string{}
	var careful []string
	codeCount := 0
	grouped := map[string]int{}
	groupDesc := map[int]string{}
	for _, p := range in.order {
		bd := in.bindings[p]
		segs := bd.Segs
		if len(segs) >= 3 && segs[0] == "users" && segs[1] == "users" {
			users[segs[2]] = append(users[segs[2]], strings.Join(segs[3:], ".")+" = "+oneLine(strings.Join(strings.Fields(bd.Value), " "), 60))
			continue
		}
		if bd.Kind == nixsrc.PackageList && (p == "environment.systemPackages" || strings.HasSuffix(p, "home.packages")) {
			pkgs = append(pkgs, bd.Items...)
			continue
		}
		if bd.Kind == nixsrc.Code {
			codeCount++
		}
		if isHardware(p) {
			continue // shown under "Made for specific hardware"
		}
		o, optName, known := lookupPrefix(ox, segs)
		cat := "Other"
		if known {
			cat = optindex.CategoryOf(o)
		}
		if known && optName != p && !strings.HasSuffix(p, ".enable") && bd.Kind == nixsrc.Literal {
			// a key inside a set-like option (i18n.extraLocaleSettings.LC_TIME): one line per option
			key := strings.TrimPrefix(p, optName+".")
			val := strings.Join(strings.Fields(bd.Value), " ")
			if i, ok := grouped[optName]; ok {
				items[i].line += fmt.Sprintf(", %s = %s", key, oneLine(val, 30))
			} else {
				grouped[optName] = len(items)
				groupDesc[len(items)] = firstSentence(o.Desc)
				items = append(items, item{cat, fmt.Sprintf("· %s: %s = %s", optName, key, oneLine(val, 30))})
			}
			continue
		}
		val := strings.Join(strings.Fields(bd.Value), " ")
		switch {
		case strings.HasSuffix(p, ".enable") && val == "true":
			what := strings.TrimSuffix(p, ".enable")
			if known {
				what = strings.TrimSuffix(strings.TrimPrefix(firstSentence(o.Desc), "Whether to enable "), ".")
			}
			items = append(items, item{cat, fmt.Sprintf("✓ %s  (%s)", what, strings.TrimSuffix(p, ".enable"))})
		case strings.HasSuffix(p, ".enable") && val == "false":
			items = append(items, item{cat, fmt.Sprintf("✗ turns off %s", strings.TrimSuffix(p, ".enable"))})
		case bd.Kind == nixsrc.Code:
			items = append(items, item{cat, fmt.Sprintf("· %s = (computed: %s)", p, bd.Detail)})
		default:
			desc := ""
			if known {
				desc = " — " + firstSentence(o.Desc)
			}
			items = append(items, item{cat, fmt.Sprintf("· %s = %s%s", p, oneLine(val, 50), desc)})
		}
		if why := riskyBecause(p); why != "" {
			careful = append(careful, fmt.Sprintf("%s = %s: %s", p, oneLine(val, 40), why))
		}
	}
	for i, d := range groupDesc {
		items[i].line += " — " + d
	}
	b.WriteString("\nWhat it sets up\n")
	sort.SliceStable(items, func(i, j int) bool { return items[i].cat < items[j].cat })
	last := ""
	for _, it := range items {
		if it.cat != last {
			fmt.Fprintf(&b, "  %s\n", it.cat)
			last = it.cat
		}
		fmt.Fprintf(&b, "    %s\n", it.line)
	}

	// 2. software
	if len(pkgs) > 0 {
		fmt.Fprintf(&b, "\nSoftware (%d packages)\n", len(pkgs))
		for _, n := range pkgs {
			desc := ""
			if ix != nil {
				if p, ok := ix.Lookup(n); ok {
					desc = " — " + firstSentence(p.Desc)
				} else {
					desc = " — (not in your NixOS version's catalogue)"
				}
			}
			fmt.Fprintf(&b, "  %s%s\n", n, desc)
		}
	}

	// 3. users
	if len(users) > 0 {
		b.WriteString("\nUsers it creates or changes\n")
		names := make([]string, 0, len(users))
		for n := range users {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			admin := ""
			for _, s := range users[n] {
				if strings.Contains(s, "extraGroups") && strings.Contains(s, "wheel") {
					admin = " (administrator)"
				}
				if strings.HasPrefix(s, "password =") || strings.HasPrefix(s, "initialPassword =") || strings.HasPrefix(s, "hashedPassword =") {
					careful = append(careful, fmt.Sprintf("user %s has a password written in the configuration (%s)", n, strings.SplitN(s, " ", 2)[0]))
				}
			}
			fmt.Fprintf(&b, "  %s%s: %s\n", n, admin, strings.Join(users[n], "; "))
		}
	}

	// 4. hardware it assumes
	var hw []string
	// a configuration read on its own machine (/etc/nixos) names disks that
	// are here: its hardware settings are this machine's, not someone else's
	disks, here := 0, 0
	for _, p := range in.order {
		bd := in.bindings[p]
		switch {
		case strings.HasPrefix(p, "fileSystems.") && strings.HasSuffix(p, ".device"):
			dev := strings.Trim(bd.Value, `"`)
			where := "exists only on the original machine"
			disks++
			if strings.HasPrefix(dev, "/dev/") && fileExists(dev) {
				where, here = "on this machine", here+1
			}
			hw = append(hw, fmt.Sprintf("disk partition for %s: %s (%s)", strings.TrimSuffix(strings.TrimPrefix(bd.Path, "fileSystems."), ".device"), oneLine(dev, 60), where))
		case p == "boot.initrd.availableKernelModules" || p == "boot.kernelModules":
			hw = append(hw, fmt.Sprintf("drivers %s: %s", p, oneLine(strings.Join(strings.Fields(bd.Value), " "), 70)))
		case strings.HasPrefix(p, "hardware.cpu."):
			hw = append(hw, fmt.Sprintf("CPU: %s", p))
		case strings.HasPrefix(p, "networking.interfaces."):
			hw = append(hw, fmt.Sprintf("network interface %s", strings.SplitN(strings.TrimPrefix(p, "networking.interfaces."), ".", 2)[0]))
		}
	}
	for _, e := range in.external {
		if isHardwareProfile(e) {
			hw = append(hw, "hardware profile from nixos-hardware: "+oneLine(e, 80))
		}
	}
	switch {
	case len(hw) > 0 && disks > 0 && here == disks:
		b.WriteString("\nMade for specific hardware: this machine's own (its disks are here); on another machine, replace it\n")
	case len(hw) > 0:
		b.WriteString("\nMade for specific hardware (replace with your own before using it)\n")
	}
	if len(hw) > 0 {
		for _, h := range dedupe(hw) {
			fmt.Fprintf(&b, "  ! %s\n", h)
		}
	}

	// 5. things to be careful with
	if v, ok := in.bindings["networking.firewall.allowedTCPPorts"]; ok {
		careful = append(careful, "opens network ports (TCP) "+strings.Join(strings.Fields(v.Value), " ")+" to other computers")
	}
	if v, ok := in.bindings["networking.firewall.enable"]; ok && strings.TrimSpace(v.Value) == "false" {
		careful = append(careful, "turns the firewall OFF")
	}
	if v, ok := in.bindings["services.openssh.settings.PasswordAuthentication"]; ok && strings.TrimSpace(v.Value) == "true" {
		careful = append(careful, "allows SSH logins with a password")
	}
	if v, ok := in.bindings["nixpkgs.config.allowUnfree"]; ok && strings.TrimSpace(v.Value) == "true" {
		careful = append(careful, "allows unfree (non open source) software")
	}
	if v, ok := in.bindings["users.mutableUsers"]; ok && strings.TrimSpace(v.Value) == "false" {
		careful = append(careful, "users.mutableUsers = false: passwords set with passwd are lost; only the configuration decides who can log in")
	}
	for _, f := range in.fetches {
		pin := "unpinned: it gets whatever is newest"
		if f.Rev != "" {
			pin = "pinned to " + f.Rev
		}
		careful = append(careful, fmt.Sprintf("downloads and runs code from %s (%s)", f.URL, pin))
	}
	for _, e := range in.external {
		switch {
		case isHardwareProfile(e) || strings.Contains(e, "modulesPath"):
		case strings.HasPrefix(e, "[") || len(e) < 3:
			careful = append(careful, "part of its imports is computed by code")
		default:
			careful = append(careful, "imports code from outside these files: "+oneLine(e, 70))
		}
	}
	if codeCount > 0 {
		careful = append(careful, fmt.Sprintf("%d settings are computed by Nix code; what they do is only certain after evaluating (gennix vm)", codeCount))
	}
	if len(careful) > 0 {
		b.WriteString("\nThings to be careful with\n")
		for _, c := range dedupe(careful) {
			fmt.Fprintf(&b, "  ! %s\n", c)
		}
	}

	// 6. compared with yours
	if a.SystemConfig != "" {
		mine := a.ConfigValues()
		var added, lost, diff []string
		for p, bd := range in.bindings {
			if !strings.HasSuffix(p, ".enable") || strings.TrimSpace(bd.Value) != "true" {
				continue
			}
			if m, ok := mine[p]; !ok || strings.TrimSpace(m.Value) != "true" {
				added = append(added, strings.TrimSuffix(p, ".enable"))
			}
		}
		for p, m := range mine {
			if !strings.HasSuffix(p, ".enable") || strings.TrimSpace(m.Value) != "true" {
				continue
			}
			if bd, ok := in.bindings[p]; !ok || strings.TrimSpace(bd.Value) != "true" {
				lost = append(lost, strings.TrimSuffix(p, ".enable"))
			}
		}
		for _, p := range []string{"networking.hostName", "time.timeZone", "i18n.defaultLocale", "console.keyMap", "services.xserver.xkb.layout", "system.stateVersion"} {
			m, okm := mine[p]
			t, okt := in.bindings[p]
			if okm && okt && strings.TrimSpace(m.Value) != strings.TrimSpace(t.Value) {
				diff = append(diff, fmt.Sprintf("%s: yours %s, theirs %s", p, strings.TrimSpace(m.Value), strings.TrimSpace(t.Value)))
			}
		}
		myPkgs := a.Installed()
		var newPkgs, gonePkgs []string
		for _, p := range pkgs {
			if !slices.Contains(myPkgs, p) {
				newPkgs = append(newPkgs, p)
			}
		}
		for _, p := range myPkgs {
			if !slices.Contains(pkgs, p) {
				gonePkgs = append(gonePkgs, p)
			}
		}
		sort.Strings(added)
		sort.Strings(lost)
		fmt.Fprintf(&b, "\nCompared with your configuration %q\n", a.ConfigName)
		list := func(mark, what string, xs []string) {
			if len(xs) > 0 {
				fmt.Fprintf(&b, "  %s %s: %s\n", mark, what, strings.Join(xs, ", "))
			}
		}
		list("+", "it turns on", added)
		list("-", "you would lose", lost)
		list("+", "new software", newPkgs)
		list("-", "software you would lose", gonePkgs)
		for _, d := range diff {
			fmt.Fprintf(&b, "  ~ %s\n", d)
		}
		if len(added)+len(lost)+len(newPkgs)+len(gonePkgs)+len(diff) == 0 {
			b.WriteString("  no differences in services, software or basic settings\n")
		}
	}

	b.WriteString("\nThis was read, not run. To try it safely: create a configuration from it, replace its hardware\n")
	b.WriteString("settings with yours, and boot it in a VM (gennix vm) before deploying anything.\n")
	return b.String(), nil
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// lookupPrefix finds the option a path belongs to: the path itself, or the
// longest prefix that is an option (i18n.extraLocaleSettings for
// i18n.extraLocaleSettings.LC_TIME, nixpkgs.config for nixpkgs.config.allowUnfree).
func lookupPrefix(ox *optindex.Index, segs []string) (optindex.Option, string, bool) {
	for n := len(segs); n > 0; n-- {
		name := strings.Join(segs[:n], ".")
		if o, ok := ox.Lookup(name); ok {
			return o, name, true
		}
	}
	return optindex.Option{}, "", false
}

// isHardware reports settings that describe one particular machine.
func isHardware(p string) bool {
	for _, h := range []string{"fileSystems.", "swapDevices", "boot.initrd.availableKernelModules", "boot.initrd.kernelModules",
		"boot.kernelModules", "boot.extraModulePackages", "hardware.cpu.", "nixpkgs.hostPlatform", "networking.interfaces."} {
		if strings.HasPrefix(p, h) {
			return true
		}
	}
	return false
}

// riskyBecause explains settings that deserve attention before using someone
// else's configuration ("" for ordinary settings).
func riskyBecause(p string) string {
	switch {
	case p == "boot.kernelPackages":
		return "uses a different kernel than the NixOS default"
	case strings.HasPrefix(p, "boot.kernelParams"):
		return "changes kernel boot parameters"
	case strings.HasPrefix(p, "security.sudo") || strings.HasPrefix(p, "security.doas") || strings.HasPrefix(p, "security.pam"):
		return "changes who may log in or become administrator"
	case strings.HasPrefix(p, "systemd."):
		return "changes low-level system services"
	case p == "system.stateVersion":
		return "keep YOUR machine's own value here; it is not a version to upgrade"
	}
	return ""
}

// isHardwareProfile recognizes imports from nixos-hardware (often an input
// called "hardware" or "nixos-hardware").
func isHardwareProfile(e string) bool {
	return strings.Contains(e, "nixos-hardware") || strings.Contains(e, "hardware.nixosModules")
}

// InspectHosts lists the machines of a flake source (nil for a plain configuration).
func (a *App) InspectHosts(ctx context.Context, src string) ([]string, error) {
	dir, _, err := resolveSource(ctx, src)
	if err != nil {
		return nil, err
	}
	if !fileExists(filepath.Join(dir, "flake.nix")) {
		return nil, nil
	}
	hosts, err := flakeHosts(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(hosts))
	for n := range hosts {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}
