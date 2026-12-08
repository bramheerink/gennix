// Package optindex is the catalogue of all NixOS options (the same data as the
// "Options" tab on search.nixos.org: channels.nixos.org/<channel>/options.json.br),
// cached in ~/.cache/gennix.
package optindex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gennix/internal/fts"
	"gennix/internal/release"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/andybalholm/brotli"

	"gennix/internal/nixexpr"
)

type Option struct {
	Name     string `json:"n"`
	Type     string `json:"t"`
	Default  string `json:"d,omitempty"`
	Desc     string `json:"x,omitempty"`
	ReadOnly bool   `json:"r,omitempty"`
	Decl     string `json:"p,omitempty"` // module that declares the option, e.g. services/networking/ssh/sshd.nix
	Source   string `json:"s,omitempty"` // "" for NixOS itself, "yours:<file>" for the configuration's own modules
}

type Index struct {
	Channel string
	Updated time.Time
	Opts    []Option

	byName    map[string]int
	wildcards []int      // options with <name>-style segments
	wildSegs  [][]string // their names, split once (lookups are hot: every redraw)

	// search text per option, prepared on the first search (see rank.go)
	searchOnce         sync.Once
	ftsPath            string           // where the full-text index of this catalogue lives ("" = none)
	byPrefix           map[string][]int // first one and two letters of the words in a name → options
	fts                atomic.Pointer[fts.Index]
	closed             atomic.Bool
	hay, nameHay, text []string
	cats               []*Category
	lowerName          []string
	lowerDesc          []string
}

func CachePath(channel string) (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gennix", "options-"+channel+".json"), nil
}

func Load(channel string) (*Index, error) {
	path, err := CachePath(channel)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	st, _ := os.Stat(path)
	ix := &Index{Channel: channel, Updated: st.ModTime()}
	if err := json.Unmarshal(b, &ix.Opts); err != nil {
		// cut short or damaged: fetch it again
		return nil, fmt.Errorf("%s is damaged (%v): %w", path, err, os.ErrNotExist)
	}
	if len(ix.Opts) > 0 && ix.Opts[len(ix.Opts)/2].Decl == "" {
		return nil, os.ErrNotExist // cache from an older gennix version: fetch again
	}
	ix.build()
	ix.ftsPath = path + ".fts"
	go ix.searchOnce.Do(ix.buildSearch) // ready before the first search
	return ix, nil
}

func Ensure(ctx context.Context, channel string) (*Index, error) {
	ix, err := Load(channel)
	if errors.Is(err, os.ErrNotExist) {
		return Update(ctx, channel)
	}
	return ix, err
}

// Update downloads the current option catalogue (refresh).
func Update(ctx context.Context, channel string) (*Index, error) {
	return UpdateFrom(ctx, channel, "https://channels.nixos.org/"+channel)
}

// UpdateFrom downloads the catalogue published at base (a channel, or one
// release on releases.nixos.org) and records which release it is.
func UpdateFrom(ctx context.Context, channel, base string) (*Index, error) {
	url := base + "/options.json.br"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "gennix")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	opts, err := parse(brotli.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parsing option catalogue: %w", err)
	}

	path, err := CachePath(channel)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	data, err := json.Marshal(opts)
	if err != nil {
		return nil, err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid()) // per process: two gennix may download at once
	if err := writeSynced(tmp, data); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	release.Record(path, release.Find(resp.Request.URL.String()))
	ix := &Index{Channel: channel, Updated: time.Now(), Opts: opts}
	ix.build()
	ix.ftsPath = path + ".fts"
	go ix.searchOnce.Do(ix.buildSearch) // ready before the first search
	return ix, nil
}

var roleRe = regexp.MustCompile("\\{[a-z]+\\}`([^`]*)`")

func cleanDoc(s string) string {
	s = roleRe.ReplaceAllString(s, "$1")
	var paras []string
	for _, p := range strings.Split(s, "\n\n") {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			paras = append(paras, p)
		}
	}
	return strings.Join(paras, "\n\n")
}

func parse(r io.Reader) ([]Option, error) {
	var raw map[string]struct {
		Description string          `json:"description"`
		Type        string          `json:"type"`
		Default     json.RawMessage `json:"default"`
		ReadOnly    bool            `json:"readOnly"`
		Decls       []string        `json:"declarations"`
	}
	if err := json.NewDecoder(r).Decode(&raw); err != nil {
		return nil, err
	}
	opts := make([]Option, 0, len(raw))
	for name, o := range raw {
		if strings.HasPrefix(name, "<") {
			continue // internal import pseudo-options
		}
		decl := ""
		if len(o.Decls) > 0 {
			decl = strings.TrimPrefix(o.Decls[0], "nixos/modules/")
		}
		opts = append(opts, Option{
			Name: name, Type: o.Type, Desc: cleanDoc(o.Description),
			Default: renderDefault(o.Default), ReadOnly: o.ReadOnly, Decl: decl,
		})
	}
	sort.Slice(opts, func(i, j int) bool { return opts[i].Name < opts[j].Name })
	return opts, nil
}

// renderDefault: {"_type":"literalExpression","text":"…"} or a plain JSON value.
func renderDefault(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var lit struct {
		Type string `json:"_type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &lit) == nil && lit.Type != "" {
		return strings.TrimSpace(lit.Text)
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	return nixexpr.Value(v)
}

func (ix *Index) build() {
	ix.byName = make(map[string]int, len(ix.Opts))
	ix.wildcards, ix.wildSegs = nil, nil
	ix.lowerName = make([]string, len(ix.Opts))
	ix.lowerDesc = make([]string, len(ix.Opts))
	for i, o := range ix.Opts {
		ix.byName[o.Name] = i
		ix.lowerName[i] = strings.ToLower(o.Name)
		ix.lowerDesc[i] = strings.ToLower(o.Desc)
		if strings.Contains(o.Name, "<") || strings.Contains(o.Name, "*") {
			ix.wildcards = append(ix.wildcards, i)
			ix.wildSegs = append(ix.wildSegs, strings.Split(o.Name, "."))
		}
	}
}

// Lookup finds an option, also when a concrete name fills in a
// placeholder (users.users.aph.isNormalUser -> users.users.<name>.isNormalUser).
func (ix *Index) Lookup(name string) (Option, bool) {
	if i, ok := ix.byName[name]; ok {
		return ix.Opts[i], true
	}
	segs := strings.Split(name, ".")
	for k, i := range ix.wildcards {
		pat := ix.wildSegs[k]
		if len(pat) != len(segs) {
			continue
		}
		match := true
		for k := range pat {
			if pat[k] != segs[k] && !strings.HasPrefix(pat[k], "<") && pat[k] != "*" {
				match = false
				break
			}
		}
		if match {
			return ix.Opts[i], true
		}
	}
	return Option{}, false
}

// Validate roughly checks a value against the type from the catalogue. The real
// check is the evaluation; this catches the obvious mistakes early.
func (o Option) Validate(v any) error {
	if o.ReadOnly {
		return fmt.Errorf("%s is read-only in NixOS", o.Name)
	}
	t := o.Type
	nullable := strings.HasPrefix(t, "null or ")
	if v == nil {
		if nullable {
			return nil
		}
		return fmt.Errorf("%s cannot be empty (null); type: %s", o.Name, t)
	}
	base := strings.TrimPrefix(t, "null or ")
	bad := func() error { return fmt.Errorf("%s expects %s, got %s", o.Name, t, nixexpr.Value(v)) }
	switch {
	case base == "boolean":
		if _, ok := v.(bool); !ok {
			return bad()
		}
	case strings.Contains(base, "integer") && !strings.Contains(base, " or "):
		f, ok := v.(float64)
		if !ok || f != float64(int64(f)) {
			return bad()
		}
	case strings.HasPrefix(base, "one of "):
		allowed := strings.Split(strings.TrimPrefix(base, "one of "), ", ")
		got := nixexpr.Value(v)
		for _, a := range allowed {
			if a == got {
				return nil
			}
		}
		return fmt.Errorf("%s must be one of: %s", o.Name, strings.TrimPrefix(base, "one of "))
	case base == "string" || strings.HasPrefix(base, "string matching") || base == "non-empty string" ||
		base == "absolute path" || strings.HasPrefix(base, "strings concatenated"):
		if _, ok := v.(string); !ok {
			return bad()
		}
	case base == "string without spaces":
		s, ok := v.(string)
		if !ok {
			return bad()
		}
		if strings.ContainsAny(s, " \t") {
			return fmt.Errorf("%s cannot contain spaces (e.g. America/New_York, not \"New York\")", o.Name)
		}
	case strings.HasPrefix(base, "list of "):
		if _, ok := v.([]any); !ok {
			return bad()
		}
	}
	return nil
}

// Age returns a human-readable age, e.g. "3 days".
func (ix *Index) Age() string {
	d := time.Since(ix.Updated)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// FromOptions builds an index from options in memory (for tests).
func FromOptions(channel string, opts []Option) *Index {
	ix := &Index{Channel: channel, Opts: opts, Updated: time.Now()}
	ix.build()
	return ix
}

// WithExtra returns an index that also contains extra options (e.g. the ones
// declared by the configuration's own modules).
func (ix *Index) WithExtra(extra []Option) *Index {
	if len(extra) == 0 {
		return ix
	}
	n := &Index{Channel: ix.Channel, Updated: ix.Updated, Opts: append(append([]Option(nil), ix.Opts...), extra...)}
	n.build()
	return n
}

// advancedPrefixes are options whose wrong value can make a machine
// unbootable, lock you out, or make services misread their data. They are
// hidden in the basic view and need an explicit "advanced" to change.
var advancedPrefixes = []string{
	"boot.", "fileSystems.", "swapDevices", "system.stateVersion", "system.activationScripts",
	"users.mutableUsers", "users.allowNoPasswordLogin", "security.sudo.", "security.doas.", "security.pam.",
	"security.wrappers", "nix.settings.", "nix.package", "systemd.", "networking.interfaces.",
	"networking.useNetworkd", "nixpkgs.hostPlatform", "nixpkgs.system", "nixpkgs.overlays",
	"hardware.enableAllFirmware", "powerManagement.resumeCommands", "zramSwap.",
	// security: who can log in or run things as root, and what is exposed
	"security.", "environment.etc", "services.cron.", "networking.firewall.enable", "services.openssh.settings.",
	"services.getty.autologin", "services.displayManager.autoLogin", "nix.extraOptions",
	"services.openssh.extraConfig", "services.openssh.authorizedKeysCommand", "networking.firewall.extraCommands",
	"networking.firewall.extraStopCommands", "networking.nftables.ruleset", "services.udev.extraRules",
	"environment.shellInit", "environment.loginShellInit", "environment.interactiveShellInit",
	"programs.bash.shellInit", "programs.bash.loginShellInit", "programs.bash.interactiveShellInit",
	"programs.zsh.shellInit", "programs.zsh.loginShellInit",
}

// advancedParts are option name parts that make an option Advanced wherever
// they appear (e.g. users.users.<name>.openssh.authorizedKeys.keys).
var advancedParts = []string{".openssh.authorizedKeys", ".password", ".initialPassword", ".hashedPassword", ".initialHashedPassword", ".hashedPasswordFile", ".passwordFile"}

// AdvancedWhy explains, for some Advanced options, more than the general risk.
func (o Option) AdvancedWhy() string {
	switch {
	case o.holdsSecret() && !strings.HasSuffix(o.Name, ".password") && !strings.HasSuffix(o.Name, ".initialPassword"):
		return "a secret written here is stored in plain text, in the version history and in the world-readable Nix store; use the option's File variant (e.g. pskFile, passwordFile) pointing to a file outside the configuration"
	case strings.HasSuffix(o.Name, ".password") || strings.HasSuffix(o.Name, ".initialPassword"):
		return "a password written here is stored in plain text, in the version history and in the world-readable Nix store; use hashedPassword (make one with: mkpasswd) or passwd"
	case strings.Contains(o.Name, ".openssh.authorizedKeys"):
		return "every key listed here can log in as that user over SSH"
	case strings.HasPrefix(o.Name, "security.") || strings.HasPrefix(o.Name, "services.openssh.settings."):
		return "it decides who can log in or become root"
	case strings.HasPrefix(o.Name, "environment.etc") || strings.HasPrefix(o.Name, "services.cron."):
		return "it can change any system file or run commands as root"
	case strings.HasPrefix(o.Name, "nix."):
		return "it changes how Nix builds as root (hooks, trusted users, sandbox)"
	case strings.Contains(o.Name, "extraRules") || strings.Contains(o.Name, "extraCommands") || strings.Contains(o.Name, "extraConfig") || strings.Contains(o.Name, "ShellInit") || strings.HasSuffix(o.Name, "ruleset"):
		return "it runs or configures code as root for every login or packet"
	case o.Name == "networking.firewall.enable":
		return "turning the firewall off exposes every listening service to the network"
	}
	return "a wrong value can make the machine unbootable or lock you out"
}

// Advanced reports whether the option belongs to the Advanced section.
func (o Option) Advanced() bool {
	if o.Source == "home" {
		return o.Name == "home.stateVersion" || o.Name == "home.username" || o.Name == "home.homeDirectory"
	}
	for _, p := range advancedPrefixes {
		if strings.HasPrefix(o.Name, p) {
			return true
		}
	}
	for _, p := range advancedParts {
		if strings.Contains(o.Name, p+".") || strings.HasSuffix(o.Name, p) {
			return true
		}
	}
	return o.codeLike() || o.holdsSecret()
}

// plainValue: a type that cannot hold code or a secret (on, off, a number).
func (o Option) plainValue() bool {
	switch strings.TrimPrefix(o.Type, "null or ") {
	case "boolean", "signed integer", "unsigned integer, meaning >=0", "16 bit unsigned integer; between 0 and 65535 (both inclusive)", "positive integer, meaning >0":
		return true
	}
	return false
}

// codeLike: the name says the value is code (and the type does not say otherwise).
func (o Option) codeLike() bool { return codeName(o.Name) != "" && !o.plainValue() }

// holdsSecret: the name says the value is a secret itself, and the type is
// text (a path, a file, an on/off or a list of settings is not; an unknown
// type counts).
func (o Option) holdsSecret() bool {
	if !SecretName(o.Name) || o.plainValue() {
		return false
	}
	t := o.Type
	return t == "" || !strings.Contains(t, "path") && !strings.Contains(t, "submodule") && !strings.HasPrefix(t, "list of") && t != "anything"
}

// Lists cannot cover every option of every module, so names say it too: an
// option whose name says it holds code, or settings that change what code
// runs, is Advanced wherever it is (services.x.preStart, programs.zsh.
// promptInit, networking.networkmanager.dispatcherScripts, ….extraConfig).
var (
	codeLast = regexp.MustCompile(`(?i)(commands?|scripts?|init|hooks?|^extra\w*(config|rules|options|setup)|^(pre|post)\w*(start|stop)|^exec\w*|^action)$`)
	// root code and unsafe software without code in its name
	codePrefixes = []string{"environment.extraInit", "services.acpid.", "nixpkgs.config.permittedInsecurePackages",
		"nixpkgs.config.allowInsecurePredicate", "nixpkgs.config.allowBroken", "system.userActivationScripts",
		"system.extraSystemBuilderCmds"}
	// a secret in the configuration ends up in git and the world-readable
	// Nix store; the option's …File variant keeps it out
	secretLast = regexp.MustCompile(`(?i)^(psk|pskraw|password|passphrase|secret|\w*secret|\w*token|api_?key|private_?key|auth_?key|credentials?)$`)
)

// codeName says why the option's name marks it as code, or "".
func codeName(name string) string {
	for _, p := range codePrefixes {
		if name == p || strings.HasPrefix(name, p+".") || strings.HasSuffix(p, ".") && strings.HasPrefix(name, p) {
			return "it runs code as root or allows software with known security holes"
		}
	}
	segs := strings.Split(name, ".")
	if codeLast.MatchString(segs[len(segs)-1]) {
		return "it holds code or settings that run as root or as every user"
	}
	return ""
}

// SecretName: the option's name says it holds a secret itself (not a file
// with one: passwordFile, pskFile, tokenPath are fine).
func SecretName(name string) bool {
	segs := strings.Split(name, ".")
	return secretLast.MatchString(segs[len(segs)-1])
}

// LookupParent finds the nearest enclosing option of name whose value is an
// attribute set or submodule that the catalogue does not describe further
// (e.g. programs.dconf.profiles for programs.dconf.profiles.user.databases).
// Settings below it exist, but only NixOS itself can check them.
func (ix *Index) LookupParent(name string) (Option, bool) {
	segs := strings.Split(name, ".")
	for n := len(segs) - 1; n >= 2; n-- {
		o, ok := ix.Lookup(strings.Join(segs[:n], "."))
		if !ok {
			continue
		}
		t := o.Type
		if strings.Contains(t, "attribute set of") || strings.Contains(t, "submodule") || t == "nixpkgs config" {
			return o, true
		}
		return Option{}, false // a plain value: nothing can be below it
	}
	return Option{}, false
}

// Release is the NixOS release the cached catalogue came from ("" = unknown).
func Release(channel string) string {
	p, _ := CachePath(channel)
	return release.Of(p)
}

// writeSynced writes a file and waits until it is on the disk, so a crash
// right after the rename cannot leave a cache that is cut short.
func writeSynced(path string, data []byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Some settings are an ordinary choice for you but not something an agent
// should make on its own: a prompt-injected agent could open the machine to
// the network, send its name lookups elsewhere, or change what runs in every
// shell. An agent proposes these; you make them.
var (
	agentPrefixes = []string{
		// remote access and exposure
		"services.openssh.", "services.tailscale.", "services.zerotierone.", "services.xrdp.", "services.teamviewer.",
		"services.rustdesk-server.", "services.sunshine.", "services.x2goserver.", "services.netbird.",
		"networking.firewall.", "networking.nftables.", "networking.wireguard.", "networking.wg-quick.",
		// where names resolve, whom to trust
		"networking.hosts", "networking.extraHosts", "networking.nameservers", "networking.resolvconf.",
		"services.resolved.", "programs.ssh.", "security.pki.",
		// what runs in every shell, which libraries load
		"environment.variables", "environment.sessionVariables", "environment.shellAliases",
	}
	agentLast = regexp.MustCompile(`(?i)^(openfirewall|shellaliases|listenaddresses?|bind|host|port|ports)$`)
)

// AgentRestricted says why an agent may not set the option on its own, or "".
func AgentRestricted(name string) string {
	for _, p := range agentPrefixes {
		if name == strings.TrimSuffix(p, ".") || strings.HasPrefix(name, p) || !strings.HasSuffix(p, ".") && strings.HasPrefix(name, p+".") {
			return "it changes who can reach this machine, where it looks up names, or what runs in every shell"
		}
	}
	segs := strings.Split(name, ".")
	if agentLast.MatchString(segs[len(segs)-1]) {
		return "it opens or moves a network port"
	}
	return ""
}
