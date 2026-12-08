// Package apps links NixOS modules to the software they are about, so a
// program's settings (services.syncthing.*, programs.steam.*, the SSH keys of
// a user, …) can be shown with the program itself.
//
// NixOS keeps two worlds apart: packages (nixpkgs/pkgs) do not know about
// NixOS, and modules (nixpkgs/nixos/modules) point at their package through
// lib.mkPackageOption (services.syncthing.package). The unit is the module
// file: it may declare options outside its own name (sshd.nix declares
// users.users.<name>.openssh.authorizedKeys). One program can have several
// modules (programs/ssh.nix for the client, services/.../sshd.nix for the
// server).
//
// Links, most certain first:
//  1. the module's own <prefix>.package option, by its default
//  2. a module file named like a package (syncthing.nix, nginx/default.nix)
//  3. overrides.txt: corrections and modules that are not about software
package apps

import (
	_ "embed"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"

	"gennix/internal/optindex"
	"gennix/internal/pkgindex"
)

// A Module is one NixOS module file of an app.
type Module struct {
	File    string   // e.g. services/networking/ssh/sshd.nix
	Prefix  string   // its main option prefix, e.g. services.openssh
	Kind    string   // "service" (runs in the background), "program" or "other"
	Enable  string   // the option that turns it on, if any
	Options []string // the options it declares
	Via     string   // how it was linked: "package option", "file name", "override"
}

// An App is a piece of software with the modules that set it up.
type App struct {
	Package string // package attribute (the module's default, e.g. postgresql_17)
	Family  string // the program without its version, e.g. postgresql
	Modules []Module
}

// Index maps software to modules and back.
type Index struct {
	byFamily map[string]*App
	byLoose  map[string]*App // by pkgindex family (nginx → the app of nginxStable)
	byFile   map[string]*App
	byOption map[string]*App
	Apps     []*App
}

//go:embed overrides.txt
var overridesTxt string

// Overrides parses overrides.txt: module file → package ("" = not an app).
func Overrides() map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(overridesTxt, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		if len(f) != 2 {
			continue
		}
		if f[1] == "-" {
			f[1] = ""
		}
		m[f[0]] = f[1]
	}
	return m
}

var pkgRef = regexp.MustCompile(`pkgs\.([A-Za-z0-9_'.-]+)`)

var (
	cacheMu sync.Mutex
	cache   = map[[2]any]*Index{}
)

// Build links the modules of ox to the packages of ix (cached per pair).
func Build(ox *optindex.Index, ix *pkgindex.Index) *Index {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	key := [2]any{ox, ix}
	if x, ok := cache[key]; ok {
		return x
	}
	x := build(ox, ix)
	cache[key] = x
	return x
}

func build(ox *optindex.Index, ix *pkgindex.Index) *Index {
	// file names only match top-level packages (not python313Packages.x);
	// a package option may name any package (kdePackages.kdeconnect-kde)
	have, haveAll := map[string]bool{}, map[string]bool{}
	for _, p := range ix.Pkgs {
		haveAll[p.Attr] = true
		if !strings.Contains(p.Attr, ".") {
			have[p.Attr] = true
		}
	}
	// the modules and their options
	type mod struct {
		opts     []optindex.Option
		prefixes map[string]int
	}
	mods := map[string]*mod{}
	var files []string
	for _, o := range ox.Opts {
		if o.Decl == "" || o.Source != "" {
			continue
		}
		m := mods[o.Decl]
		if m == nil {
			m = &mod{prefixes: map[string]int{}}
			mods[o.Decl] = m
			files = append(files, o.Decl)
		}
		m.opts = append(m.opts, o)
		m.prefixes[prefixOf(o.Name)]++
	}
	sort.Strings(files)
	over := Overrides()
	x := &Index{byFamily: map[string]*App{}, byLoose: map[string]*App{}, byFile: map[string]*App{}, byOption: map[string]*App{}}
	for _, file := range files {
		m := mods[file]
		prefix := mainPrefix(m.prefixes)
		pkg, via := "", ""
		if p, ok := over[file]; ok {
			pkg, via = p, "override"
		} else if !appArea(file) || sharedFile(file) {
			continue
		} else {
			// <prefix>.package, wherever it is declared (services.openssh.package
			// is declared in programs/ssh.nix, not in sshd.nix)
			if p := packageOf(ox, prefix+".package", haveAll, 0); p != "" {
				pkg, via = p, "package option"
			}
			if pkg == "" {
				if n := fileName(file); have[n] {
					pkg, via = n, "file name"
				} else if have[strings.ToLower(n)] {
					pkg, via = strings.ToLower(n), "file name"
				}
			}
		}
		if pkg == "" {
			continue
		}
		if notApps[pkg] {
			continue
		}
		fam := appKey(pkg)
		app := x.byFamily[fam]
		if app == nil {
			app = &App{Package: pkg, Family: fam}
			x.byFamily[fam] = app
			if _, ok := x.byLoose[pkgindex.Family(pkg)]; !ok {
				x.byLoose[pkgindex.Family(pkg)] = app
			}
			x.Apps = append(x.Apps, app)
		}
		md := Module{File: file, Prefix: prefix, Kind: kindOf(file), Via: via}
		for _, o := range m.opts {
			md.Options = append(md.Options, o.Name)
			if o.Name == prefix+".enable" {
				md.Enable = o.Name
			}
			x.byOption[o.Name] = app
		}
		app.Modules = append(app.Modules, md)
		x.byFile[file] = app
	}
	// modules that can be switched on first (sshd before the client settings)
	for _, a := range x.Apps {
		sort.SliceStable(a.Modules, func(i, j int) bool {
			return (a.Modules[i].Enable != "") && (a.Modules[j].Enable == "")
		})
	}
	return x
}

// appArea: where modules are about one piece of software.
func appArea(file string) bool {
	for _, p := range []string{"services/", "programs/", "virtualisation/"} {
		if strings.HasPrefix(file, p) {
			return true
		}
	}
	return false
}

func kindOf(file string) string {
	switch {
	case strings.HasPrefix(file, "services/"), strings.HasPrefix(file, "virtualisation/"):
		return "service"
	case strings.HasPrefix(file, "programs/"):
		return "program"
	}
	return "other"
}

// fileName: syncthing.nix → syncthing, nginx/default.nix → nginx.
func fileName(file string) string {
	base := strings.TrimSuffix(path.Base(file), ".nix")
	if base == "default" {
		base = path.Base(path.Dir(file))
	}
	return base
}

func prefixOf(name string) string {
	s := strings.SplitN(name, ".", 3)
	if len(s) < 2 {
		return s[0]
	}
	return s[0] + "." + s[1]
}

func mainPrefix(m map[string]int) string {
	best, n := "", -1
	for p, c := range m {
		if c > n || c == n && p < best {
			best, n = p, c
		}
	}
	return best
}

// Of returns the app of a package attribute (any version: postgresql_16).
func (x *Index) Of(attr string) (*App, bool) {
	for _, list := range []func() ([]string, map[string]string){Desktop, HomeServer} {
		if _, alias := list(); alias[attr] != "" {
			attr = alias[attr]
		}
	}
	if a, ok := x.byFamily[appKey(attr)]; ok {
		return a, true
	}
	a, ok := x.byLoose[pkgindex.Family(attr)]
	return a, ok
}

// OfOption returns the app an option belongs to.
func (x *Index) OfOption(name string) (*App, bool) {
	a, ok := x.byOption[name]
	return a, ok
}

// OfFile returns the app of a module file.
func (x *Index) OfFile(file string) (*App, bool) {
	a, ok := x.byFile[file]
	return a, ok
}

var optRef = regexp.MustCompile(`^(?:config\.)?([A-Za-z][A-Za-z0-9_.-]*\.package)$`)

// packageOf resolves a package option's default to a package attribute,
// following references to other package options (services.openssh.package
// defaults to config.programs.ssh.package).
func packageOf(ox *optindex.Index, name string, have map[string]bool, depth int) string {
	o, ok := ox.Lookup(name)
	if !ok || depth > 3 {
		return ""
	}
	def := strings.TrimSpace(o.Default)
	if mm := optRef.FindStringSubmatch(def); mm != nil {
		return packageOf(ox, mm[1], have, depth+1)
	}
	if mm := pkgRef.FindStringSubmatch(def); mm != nil {
		// the longest name that is a package: pkgs.kdePackages.kdeconnect-kde,
		// but pkgs.tailscale for pkgs.tailscale.derper
		for a := strings.TrimSuffix(mm[1], "."); a != ""; {
			if have[a] {
				return a
			}
			i := strings.LastIndex(a, ".")
			if i < 0 {
				break
			}
			a = a[:i]
		}
	}
	return ""
}

// notApps are packages modules point at that are not a program of their
// own (the build environment, the C library, …).
var notApps = map[string]bool{"stdenv": true, "glibc": true, "systemd": true, "coreutils": true, "linux": true, "util-linux": true}

// sharedFile: helper files that declare options for many modules (the
// nginx/caddy virtual-host options used by dozens of web apps).
func sharedFile(file string) bool {
	return strings.Contains(path.Base(file), "options")
}

var versionSuffix = regexp.MustCompile(`(_[0-9][0-9_]*|_latest|_lts|-lts|-bin)$`)

// appKey: versions of one program are one app (postgresql_16, postgresql_17
// → postgresql); different programs with a common prefix are not
// (nginx-sso is not nginx).
func appKey(attr string) string {
	for {
		k := versionSuffix.ReplaceAllString(attr, "")
		if k == attr || k == "" {
			return attr
		}
		attr = k
	}
}

//go:embed desktop.txt
var desktopTxt string

//go:embed homeserver.txt
var homeServerTxt string

// Desktop is the curated list of desktop software (desktop.txt), in order:
// package as installed → package of its module ("" = the same).
func Desktop() (order []string, alias map[string]string) { return curated(desktopTxt) }

// HomeServer is the curated list of home-server software (homeserver.txt).
func HomeServer() (order []string, alias map[string]string) { return curated(homeServerTxt) }

func curated(txt string) (order []string, alias map[string]string) {
	alias = map[string]string{}
	for _, l := range strings.Split(txt, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		order = append(order, f[0])
		if len(f) > 1 {
			alias[f[0]] = f[1]
		}
	}
	return order, alias
}

// IsDesktop reports whether a package is on the desktop list.
func IsDesktop(attr string) bool {
	order, _ := Desktop()
	for _, p := range order {
		if p == attr {
			return true
		}
	}
	return false
}

// InstalledBy: the option that installs a package through its NixOS program
// module, when that is on (programs.firefox.enable installs firefox).
// value gives an option's value as Nix text ("" when not set). Only program
// modules count (services do not always put their package on the PATH), and
// only the package the module uses: its default, or the one in
// <module>.package.
func (x *Index) InstalledBy(attr string, value func(option string) string) string {
	a, ok := x.Of(attr)
	if !ok {
		return ""
	}
	for _, md := range a.Modules {
		if md.Enable == "" || md.Kind != "program" {
			continue
		}
		if usedPackage(a, md, value) == attr && strings.TrimSpace(value(md.Enable)) == "true" {
			return md.Enable
		}
	}
	return ""
}

// ModuleInstalled: the packages that program modules install, for the
// options set to true among options (by package, the option that does it).
func (x *Index) ModuleInstalled(options []string, value func(option string) string) map[string]string {
	out := map[string]string{}
	for _, opt := range options {
		if !strings.HasSuffix(opt, ".enable") || strings.TrimSpace(value(opt)) != "true" {
			continue
		}
		a, ok := x.OfOption(opt)
		if !ok {
			continue
		}
		for _, md := range a.Modules {
			if md.Enable == opt && md.Kind == "program" {
				out[usedPackage(a, md, value)] = opt
			}
		}
	}
	return out
}

func usedPackage(a *App, md Module, value func(string) string) string {
	v := strings.TrimSpace(value(md.Prefix + ".package"))
	if strings.HasPrefix(v, "pkgs.") && !strings.ContainsAny(v, " ({") {
		return strings.TrimPrefix(v, "pkgs.")
	}
	if v != "" {
		return "" // an expression: not known without evaluating it
	}
	return a.Package
}
