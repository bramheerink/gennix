// Package configs manages named configurations. gennix never edits the running
// system: you build configurations (each a directory with its own version
// history under ~/nixos/<name>; all of them together form one git repository
// that can be synced with GitHub), and the system only changes when you deploy one.
//
// A new configuration starts from the current system, from another
// configuration, or clean (with this machine's hardware-configuration.nix so it
// can still boot).
package configs

import (
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"gennix/internal/deploy"
	"gennix/internal/nixexpr"
	"gennix/internal/nixos"
	"gennix/internal/nixsrc"
	"gennix/internal/workspace"
)

const MainFile = "configuration.nix"

// UnreviewedFile marks a configuration adopted from elsewhere that nobody
// reviewed yet: gennix evaluates nothing of it until it is allowed.
const UnreviewedFile = workspace.UnreviewedFile

type Deploy struct {
	When    time.Time `json:"when"`
	Version string    `json:"version"`
}

type Config struct {
	Name      string    `json:"-"`
	Dir       string    `json:"-"`
	From      string    `json:"from"`
	Created   time.Time `json:"created"`
	Deployed  *Deploy   `json:"deployed,omitempty"`
	MainRel   string    `json:"main,omitempty"`      // main file relative to Dir, when not configuration.nix
	Host      string    `json:"host,omitempty"`      // flake: the nixosConfigurations entry
	Secrets   []string  `json:"-"`                   // at creation: secret-looking files kept out of the history
	Untrusted string    `json:"untrusted,omitempty"` // adopted from here and not reviewed yet
	// Target: deployed to another machine (root@host) instead of this one
	Target string `json:"target,omitempty"`
	// Nixpkgs: for a channel configuration deployed to another machine, the
	// NixOS code of that machine's channel, copied here (a store path)
	Nixpkgs string `json:"nixpkgs,omitempty"`
}

// Main is the path of the configuration's main file.
func (c Config) Main() string {
	if c.MainRel != "" {
		return filepath.Join(c.Dir, c.MainRel)
	}
	return filepath.Join(c.Dir, MainFile)
}

type state struct {
	Current string             `json:"current"`
	Configs map[string]*Config `json:"configs"`
}

type Store struct {
	Root string // e.g. ~/nixos
	// KeepSelection: creating a configuration does not select it (the MCP
	// server keeps its own selection, so an agent never changes yours)
	KeepSelection bool
	statePath     string
}

// Open opens the store in ~/nixos (override with GENNIX_HOME).
func Open() *Store {
	root := os.Getenv("GENNIX_HOME")
	if root == "" {
		root = workspace.DefaultDir()
	}
	return &Store{Root: root, statePath: filepath.Join(root, ".gennix.json")}
}

func (s *Store) load() (*state, error) {
	st := &state{Configs: map[string]*Config{}}
	b, err := os.ReadFile(s.statePath)
	if os.IsNotExist(err) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, st); err != nil {
		return nil, fmt.Errorf("%s: %w", s.statePath, err)
	}
	if st.Configs == nil {
		st.Configs = map[string]*Config{}
	}
	return st, nil
}

func (s *Store) save(st *state) error {
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	// atomically: a crash never leaves a half-written state file
	tmp := s.statePath + ".gennix-tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath)
}

// lock serialises changes to the state file between gennix processes (the
// TUI, the command line and an agent's MCP server can run at once).
func (s *Store) lock() func() {
	os.MkdirAll(s.Root, 0o755)
	f, err := os.OpenFile(filepath.Join(s.Root, ".gennix.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return func() {}
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }
}

// List returns all configurations (directories with a configuration.nix) and
// the name of the selected one.
func (s *Store) List() ([]Config, string, error) {
	st, err := s.load()
	if err != nil {
		return nil, "", err
	}
	entries, err := os.ReadDir(s.Root)
	if err != nil && !os.IsNotExist(err) {
		return nil, "", err
	}
	var out []Config
	for _, e := range entries {
		dir := filepath.Join(s.Root, e.Name())
		if !e.IsDir() {
			continue
		}
		c := Config{Name: e.Name(), Dir: dir}
		if m, ok := st.Configs[e.Name()]; ok {
			c.From, c.Created, c.Deployed, c.MainRel, c.Host, c.Untrusted, c.Target, c.Nixpkgs = m.From, m.Created, m.Deployed, m.MainRel, m.Host, m.Untrusted, m.Target, m.Nixpkgs
		}
		if _, err := os.Stat(c.Main()); err != nil {
			continue
		}
		// the mark in the configuration wins over the state file (fails closed)
		if b, err := os.ReadFile(filepath.Join(dir, UnreviewedFile)); err == nil {
			c.Untrusted = strings.TrimSpace(string(b))
			if c.Untrusted == "" {
				c.Untrusted = "an unknown source"
			}
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, st.Current, nil
}

func (s *Store) Get(name string) (Config, error) {
	list, _, err := s.List()
	if err != nil {
		return Config{}, err
	}
	for _, c := range list {
		if c.Name == name {
			return c, nil
		}
	}
	return Config{}, fmt.Errorf("no configuration named %q (see: gennix configs)", name)
}

// Current returns the selected configuration (or the only one, if there is just one).
func (s *Store) Current() (Config, error) {
	list, cur, err := s.List()
	if err != nil {
		return Config{}, err
	}
	for _, c := range list {
		if c.Name == cur {
			return c, nil
		}
	}
	if len(list) == 1 {
		return list[0], nil
	}
	if len(list) == 0 {
		return Config{}, fmt.Errorf("no configuration yet; create one with: gennix new <name> (from your current system) or gennix new <name> --clean")
	}
	return Config{}, fmt.Errorf("pick a configuration first: gennix use <name> (see: gennix configs)")
}

// Use selects the configuration that commands work on.
func (s *Store) Use(name string) error {
	if _, err := s.Get(name); err != nil {
		return err
	}
	defer s.lock()()
	st, err := s.load()
	if err != nil {
		return err
	}
	st.Current = name
	return s.save(st)
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func (s *Store) prepare(name string) (string, error) {
	if err := workspace.EnsureRepo(s.Root, ".gennix.json", ".gennix.lock", "*.gennix-tmp"); err != nil {
		return "", err
	}
	if !nameRe.MatchString(name) {
		return "", fmt.Errorf("invalid name %q: use lowercase letters, digits, '.', '_' or '-'", name)
	}
	if name == "collections" {
		return "", fmt.Errorf("the name %q is taken: ~/nixos/collections holds your collections", name)
	}
	dir := filepath.Join(s.Root, name)
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("a configuration named %q already exists", name)
	}
	return dir, nil
}

func (s *Store) register(name, from string) (Config, error) {
	defer s.lock()()
	st, err := s.load()
	if err != nil {
		return Config{}, err
	}
	st.Configs[name] = &Config{From: from, Created: time.Now()}
	if !s.KeepSelection {
		st.Current = name
	}
	if err := s.save(st); err != nil {
		return Config{}, err
	}
	return s.Get(name)
}

// systemDir is the directory of the running system's configuration.
func systemDir() string { return filepath.Dir(nixos.ConfigPath()) }

// NewFromSystem creates a configuration from the current system's configuration.
func (s *Store) NewFromSystem(name string) (Config, error) {
	dir, err := s.prepare(name)
	if err != nil {
		return Config{}, err
	}
	_, secrets, err := workspace.Init(systemDir(), dir, "Copy of the current system ("+systemDir()+")", true)
	if err != nil {
		os.RemoveAll(dir)
		return Config{}, err
	}
	c, err := s.register(name, "current system ("+systemDir()+")")
	c.Secrets = secrets
	return c, err
}

// NewFrom creates a configuration as a copy of another one.
func (s *Store) NewFrom(name, other string) (Config, error) {
	src, err := s.Get(other)
	if err != nil {
		return Config{}, err
	}
	dir, err := s.prepare(name)
	if err != nil {
		return Config{}, err
	}
	_, secrets, err := workspace.Init(src.Dir, dir, "Copy of configuration "+other, false)
	if err != nil {
		os.RemoveAll(dir)
		return Config{}, err
	}
	c, err := s.register(name, "copy of "+other)
	c.Secrets = secrets
	if err == nil && src.Untrusted != "" {
		// a copy of code nobody reviewed is just as unreviewed
		if err = s.SetUntrusted(name, src.Untrusted); err == nil {
			c.Untrusted = src.Untrusted
		}
	}
	return c, err
}

// NewClean creates a minimal configuration. It keeps this machine's
// hardware-configuration.nix, boot loader type, host name, user and
// stateVersion, so it can still boot when deployed.
func (s *Store) NewClean(name string) (Config, error) {
	dir, err := s.prepare(name)
	if err != nil {
		return Config{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Config{}, err
	}
	hw, err := os.ReadFile(filepath.Join(systemDir(), "hardware-configuration.nix"))
	if err != nil {
		os.RemoveAll(dir)
		return Config{}, fmt.Errorf("a clean configuration needs this machine's hardware-configuration.nix: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hardware-configuration.nix"), hw, 0o644); err != nil {
		return Config{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, MainFile), []byte(cleanTemplate()), 0o644); err != nil {
		return Config{}, err
	}
	if err := workspace.Commit(dir, "Clean configuration"); err != nil {
		return Config{}, err
	}
	return s.register(name, "clean")
}

// currentValue reads a fixed value from the running system's configuration.
func currentValue(option string) string {
	files, err := nixsrc.Tree(nixos.ConfigPath())
	if err != nil {
		return ""
	}
	for _, f := range files {
		for _, b := range f.Bindings {
			if b.Path == option && b.Kind == nixsrc.Literal {
				return strings.TrimSpace(b.Value)
			}
		}
	}
	return ""
}

func cleanTemplate() string {
	host, _ := os.Hostname()
	if v := currentValue("networking.hostName"); v != "" {
		if h, ok := nixexpr.Unquote(v); ok {
			host = h
		}
	}
	userName := "user"
	if u, err := user.Current(); err == nil {
		userName = u.Username
	}
	state := releaseFromOSRelease()
	if s, ok := nixexpr.Unquote(currentValue("system.stateVersion")); ok {
		state = s
	}
	boot := "  boot.loader.grub.enable = true;\n  boot.loader.grub.device = \"nodev\"; # CHECK: set the disk to install GRUB on\n"
	if _, err := os.Stat("/sys/firmware/efi"); err == nil {
		boot = "  boot.loader.systemd-boot.enable = true;\n  boot.loader.efi.canTouchEfiVariables = true;\n"
	}
	return fmt.Sprintf(`# Clean NixOS configuration, created by gennix on %s.
# hardware-configuration.nix was copied from this machine so the system can boot.
{ config, pkgs, ... }:

{
  imports = [ ./hardware-configuration.nix ];

%s
  networking.hostName = %s;
  networking.networkmanager.enable = true;

  %s = {
    isNormalUser = true;
    extraGroups = [ "wheel" "networkmanager" ];
  };

  environment.systemPackages = with pkgs; [ ];

  system.stateVersion = %s;
}
`, time.Now().Format("2006-01-02"), boot, nixexpr.Quote(host), nixsrc.RenderPath([]string{"users", "users", userName}), nixexpr.Quote(state))
}

func releaseFromOSRelease() string {
	b, _ := os.ReadFile("/etc/os-release")
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "VERSION_ID="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return "26.11"
}

// MarkDeployed records that a configuration (at a version) was deployed.
func (s *Store) MarkDeployed(name, version string) error {
	defer s.lock()()
	st, err := s.load()
	if err != nil {
		return err
	}
	c, ok := st.Configs[name]
	if !ok {
		c = &Config{Created: time.Now()}
		st.Configs[name] = c
	}
	c.Deployed = &Deploy{When: time.Now(), Version: version}
	return s.save(st)
}

// Deployed returns the name of the configuration that runs now, read from the
// running system itself (right after a rollback or a boot-menu choice too).
func (s *Store) Deployed() string {
	name, _ := deploy.RunningConfig()
	return name
}

// NewFromSource creates a configuration from a copy of src (a directory, or a
// single .nix file which becomes configuration.nix). mainRel is the main file
// relative to the copy; host is the flake machine, if any.
func (s *Store) NewFromSource(name, src, mainRel, host, from, unreviewed string) (Config, error) {
	var secrets []string
	dir, err := s.prepare(name)
	if err != nil {
		return Config{}, err
	}
	// not reviewed yet: recorded before a single file of it exists, so it is
	// never listed as trusted, not even for a moment
	if unreviewed != "" {
		unlock := s.lock()
		st, err := s.load()
		if err == nil {
			st.Configs[name] = &Config{From: from, Created: time.Now(), Untrusted: unreviewed}
			err = s.save(st)
		}
		unlock()
		if err != nil {
			return Config{}, err
		}
	}
	if st, err := os.Stat(src); err == nil && !st.IsDir() {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Config{}, err
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return Config{}, err
		}
		if err := os.WriteFile(filepath.Join(dir, MainFile), b, 0o644); err != nil {
			return Config{}, err
		}
		mainRel = ""
		err = workspace.Commit(dir, strings.ToUpper(from[:1])+from[1:])
		if err != nil {
			return Config{}, err
		}
	} else if _, secrets, err = workspace.Init(src, dir, strings.ToUpper(from[:1])+from[1:], false); err != nil {
		os.RemoveAll(dir)
		return Config{}, err
	}
	// and inside the configuration itself, committed: the mark travels with
	// copies, git clones and synced folders
	if unreviewed != "" {
		if err := os.WriteFile(filepath.Join(dir, UnreviewedFile), []byte(unreviewed+"\n"), 0o644); err != nil {
			return Config{}, err
		}
		if err := keepTracked(dir, UnreviewedFile); err != nil {
			return Config{}, err
		}
		if err := workspace.Commit(dir, "Not reviewed yet: "+unreviewed); err != nil {
			return Config{}, err
		}
	}
	unlock := s.lock()
	defer unlock()
	st, err := s.load()
	if err != nil {
		return Config{}, err
	}
	if mainRel == MainFile {
		mainRel = ""
	}
	st.Configs[name] = &Config{From: from, Created: time.Now(), MainRel: mainRel, Host: host}
	st.Configs[name].Untrusted = unreviewed
	if !s.KeepSelection {
		st.Current = name
	}
	if err := s.save(st); err != nil {
		return Config{}, err
	}
	c, err := s.Get(name)
	c.Secrets = secrets
	return c, err
}

// SetUntrusted marks a configuration as adopted from src and not reviewed
// yet (src == "": reviewed and trusted).
func (s *Store) SetUntrusted(name, src string) error {
	defer s.lock()()
	dir := filepath.Join(s.Root, name)
	mark := filepath.Join(dir, UnreviewedFile)
	if src == "" {
		if _, err := os.Stat(mark); err == nil {
			if err := os.Remove(mark); err != nil {
				return err
			}
			if err := workspace.Commit(dir, "Reviewed and allowed"); err != nil {
				return err
			}
		}
	} else if err := os.WriteFile(mark, []byte(src+"\n"), 0o644); err != nil {
		return err
	} else if err := workspace.Commit(dir, "Not reviewed yet: "+src); err != nil {
		return err
	}
	st, err := s.load()
	if err != nil {
		return err
	}
	c, ok := st.Configs[name]
	if !ok {
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf("no configuration named %q", name)
		}
		c = &Config{} // its state was lost (a copied or synced store)
		st.Configs[name] = c
	}
	c.Untrusted = src
	return s.save(st)
}

// keepTracked makes sure git records name even when the configuration's own
// .gitignore (copied from someone else's repository) lists it: the last rule
// wins, so a negation at the end keeps it in the history.
func keepTracked(dir, name string) error {
	p := filepath.Join(dir, ".gitignore")
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	rule := "!/" + name
	if lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n"); lines[len(lines)-1] == rule {
		return nil
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	b = append(b, []byte("# gennix: the not-reviewed mark is always recorded\n"+rule+"\n")...)
	return os.WriteFile(p, b, 0o644)
}

// update changes one configuration's entry in the state file.
func (s *Store) update(name string, f func(c *Config)) error {
	defer s.lock()()
	st, err := s.load()
	if err != nil {
		return err
	}
	c, ok := st.Configs[name]
	if !ok {
		if _, err := os.Stat(filepath.Join(s.Root, name)); err != nil {
			return fmt.Errorf("there is no configuration %q", name)
		}
		c = &Config{Created: time.Now()}
		st.Configs[name] = c
	}
	f(c)
	return s.save(st)
}

// SetTarget records where a configuration is deployed: "" (this machine) or
// root@host. Moving it to another machine forgets the copied channel.
func (s *Store) SetTarget(name, target string) error {
	return s.update(name, func(c *Config) {
		if c.Target != target {
			c.Nixpkgs = ""
		}
		c.Target = target
	})
}

// SetNixpkgs records the NixOS code a remote channel configuration builds with.
func (s *Store) SetNixpkgs(name, path string) error {
	return s.update(name, func(c *Config) { c.Nixpkgs = path })
}
