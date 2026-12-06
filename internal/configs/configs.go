// Package configs manages named configurations. nixtui never edits the running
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
	"time"

	"nixtui/internal/nixos"
	"nixtui/internal/nixsrc"
	"nixtui/internal/workspace"
)

const MainFile = "configuration.nix"

type Deploy struct {
	When    time.Time `json:"when"`
	Version string    `json:"version"`
}

type Config struct {
	Name     string    `json:"-"`
	Dir      string    `json:"-"`
	From     string    `json:"from"`
	Created  time.Time `json:"created"`
	Deployed *Deploy   `json:"deployed,omitempty"`
	MainRel  string    `json:"main,omitempty"` // main file relative to Dir, when not configuration.nix
	Host     string    `json:"host,omitempty"` // flake: the nixosConfigurations entry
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
	Root      string // e.g. ~/nixos
	statePath string
}

// Open opens the store in ~/nixos (override with NIXTUI_HOME).
func Open() *Store {
	root := os.Getenv("NIXTUI_HOME")
	if root == "" {
		root = workspace.DefaultDir()
	}
	return &Store{Root: root, statePath: filepath.Join(root, ".nixtui.json")}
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
	return os.WriteFile(s.statePath, append(b, '\n'), 0o644)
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
			c.From, c.Created, c.Deployed, c.MainRel, c.Host = m.From, m.Created, m.Deployed, m.MainRel, m.Host
		}
		if _, err := os.Stat(c.Main()); err != nil {
			continue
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
	return Config{}, fmt.Errorf("no configuration named %q (see: nixtui configs)", name)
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
		return Config{}, fmt.Errorf("no configuration yet; create one with: nixtui new <name> (from your current system) or nixtui new <name> --clean")
	}
	return Config{}, fmt.Errorf("pick a configuration first: nixtui use <name> (see: nixtui configs)")
}

// Use selects the configuration that commands work on.
func (s *Store) Use(name string) error {
	if _, err := s.Get(name); err != nil {
		return err
	}
	st, err := s.load()
	if err != nil {
		return err
	}
	st.Current = name
	return s.save(st)
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func (s *Store) prepare(name string) (string, error) {
	if err := workspace.EnsureRepo(s.Root, ".nixtui.json"); err != nil {
		return "", err
	}
	if !nameRe.MatchString(name) {
		return "", fmt.Errorf("invalid name %q: use lowercase letters, digits, '.', '_' or '-'", name)
	}
	dir := filepath.Join(s.Root, name)
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("a configuration named %q already exists", name)
	}
	return dir, nil
}

func (s *Store) register(name, from string) (Config, error) {
	st, err := s.load()
	if err != nil {
		return Config{}, err
	}
	st.Configs[name] = &Config{From: from, Created: time.Now()}
	st.Current = name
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
	if _, err := workspace.Init(systemDir(), dir, "Copy of the current system ("+systemDir()+")"); err != nil {
		os.RemoveAll(dir)
		return Config{}, err
	}
	return s.register(name, "current system ("+systemDir()+")")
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
	if _, err := workspace.Init(src.Dir, dir, "Copy of configuration "+other); err != nil {
		os.RemoveAll(dir)
		return Config{}, err
	}
	return s.register(name, "copy of "+other)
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
		host = strings.Trim(v, `"`)
	}
	userName := "user"
	if u, err := user.Current(); err == nil {
		userName = u.Username
	}
	state := currentValue("system.stateVersion")
	if state == "" {
		state = `"` + releaseFromOSRelease() + `"`
	}
	boot := "  boot.loader.grub.enable = true;\n  boot.loader.grub.device = \"nodev\"; # CHECK: set the disk to install GRUB on\n"
	if _, err := os.Stat("/sys/firmware/efi"); err == nil {
		boot = "  boot.loader.systemd-boot.enable = true;\n  boot.loader.efi.canTouchEfiVariables = true;\n"
	}
	return fmt.Sprintf(`# Clean NixOS configuration, created by nixtui on %s.
# hardware-configuration.nix was copied from this machine so the system can boot.
{ config, pkgs, ... }:

{
  imports = [ ./hardware-configuration.nix ];

%s
  networking.hostName = %q;
  networking.networkmanager.enable = true;

  users.users.%s = {
    isNormalUser = true;
    extraGroups = [ "wheel" "networkmanager" ];
  };

  environment.systemPackages = with pkgs; [ ];

  system.stateVersion = %s;
}
`, time.Now().Format("2006-01-02"), boot, host, userName, state)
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

// Deployed returns the name of the configuration that was deployed last.
func (s *Store) Deployed() string {
	list, _, _ := s.List()
	var best string
	var when time.Time
	for _, c := range list {
		if c.Deployed != nil && c.Deployed.When.After(when) {
			best, when = c.Name, c.Deployed.When
		}
	}
	return best
}

// NewFromSource creates a configuration from a copy of src (a directory, or a
// single .nix file which becomes configuration.nix). mainRel is the main file
// relative to the copy; host is the flake machine, if any.
func (s *Store) NewFromSource(name, src, mainRel, host, from string) (Config, error) {
	dir, err := s.prepare(name)
	if err != nil {
		return Config{}, err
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
	} else if _, err := workspace.Init(src, dir, strings.ToUpper(from[:1])+from[1:]); err != nil {
		os.RemoveAll(dir)
		return Config{}, err
	}
	st, err := s.load()
	if err != nil {
		return Config{}, err
	}
	if mainRel == MainFile {
		mainRel = ""
	}
	st.Configs[name] = &Config{From: from, Created: time.Now(), MainRel: mainRel, Host: host}
	st.Current = name
	if err := s.save(st); err != nil {
		return Config{}, err
	}
	return s.Get(name)
}
