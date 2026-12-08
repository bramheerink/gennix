package nixos

import (
	"context"
	"encoding/json"
	"fmt"
	"gennix/internal/nixexpr"
	"strings"
)

// Target says how to evaluate a configuration. The rest of gennix works the
// same for both kinds: every Nix helper receives the evaluated system (with
// config, options, pkgs and extendModules) as the argument "sys".
type Target struct {
	Kind    string // "channel" or "flake"
	Config  string // main .nix file of the configuration (what gennix edits)
	Nixpkgs string // channel: optional -I nixpkgs=…
	Flake   string // flake: flake reference, e.g. git+file:///home/me/nixos?dir=laptop
	Host    string // flake: name under nixosConfigurations
	// Machines: a flake's machines when none could be chosen (none is named
	// like this machine and there are several)
	Machines []string
	// Untrusted names where the configuration came from, when it was adopted
	// and not reviewed yet: evaluating it would run its code, so nothing is.
	Untrusted string
}

// Expr is a Nix expression for the evaluated system.
func (t Target) Expr() string {
	if t.Kind == "flake" {
		return fmt.Sprintf("(builtins.getFlake %s).nixosConfigurations.%s", nixexpr.Quote(t.Flake), nixexpr.Quote(t.Host))
	}
	// Like nixos-rebuild (<nixpkgs/nixos>): eval-config is told where it was
	// called from (modulesLocation). Without it the module list is built
	// differently, which reorders e.g. the system packages and so gives a
	// different system from the same files. Older nixpkgs have no such argument.
	return fmt.Sprintf("(let f = import <nixpkgs/nixos/lib/eval-config.nix>; in f ({ system = builtins.currentSystem; modules = [ (/. + %s) ]; }"+
		" // (if (builtins.functionArgs f) ? modulesLocation then { modulesLocation = toString <nixpkgs/nixos/default.nix>; } else { })))", nixexpr.Quote(t.Config))
}

// Args are the extra nix-instantiate / nix-build arguments for this target,
// including "sys".
func (t Target) Args() []string {
	var args []string
	if t.Nixpkgs != "" {
		args = append(args, "-I", "nixpkgs="+t.Nixpkgs)
	}
	if t.Kind == "flake" {
		args = append(args, "--option", "extra-experimental-features", "nix-command flakes")
	}
	return append(args, "--arg", "sys", t.Expr())
}

// BuildArgs are Args without "sys", for expressions that embed Expr themselves.
func (t Target) BuildArgs() []string {
	a := t.Args()
	return a[:len(a)-3]
}

// Allowed refuses to evaluate or build an untrusted configuration.
func (t Target) Allowed() error {
	if t.Kind == "flake" && t.Host == "" && len(t.Machines) > 0 {
		return fmt.Errorf("this flake describes several machines (%s) and none is named like this one; "+
			"gennix does not guess, it would build another machine's system. Choose one when adopting: gennix adopt <folder> <name> --host <machine>", strings.Join(t.Machines, ", "))
	}
	if t.Untrusted == "" {
		return nil
	}
	return fmt.Errorf("this configuration was adopted from %s and has not been reviewed yet.\n"+
		"Checking or building it runs its Nix code, which can read files on this machine.\n"+
		"Read what it does with: gennix inspect <its folder>, then allow it with: gennix trust (or key T in the TUI; never by an agent)", t.Untrusted)
}

// FlakeHosts lists the nixosConfigurations of a flake.
func FlakeHosts(ctx context.Context, flake string) ([]string, error) {
	// The expression is not a function, so the "sys" argument is ignored.
	out, err := run(ctx, Target{Kind: "flake", Flake: flake, Host: "-"}, "--eval", "--strict", "--json", "-E",
		fmt.Sprintf("builtins.attrNames (builtins.getFlake %s).nixosConfigurations", nixexpr.Quote(flake)))
	if err != nil {
		return nil, err
	}
	var hosts []string
	return hosts, json.Unmarshal(out, &hosts)
}

// RunScript evaluates a Nix helper script (a function taking sys and the given
// --argstr arguments) against the target.
func RunScript(ctx context.Context, t Target, script []byte, argstrs ...string) ([]byte, error) {
	var out []byte
	err := withScript("helper.nix", script, func(p string) error {
		args := []string{"--eval", "--strict", "--json", p}
		for i := 0; i+1 < len(argstrs); i += 2 {
			args = append(args, "--argstr", argstrs[i], argstrs[i+1])
		}
		var err error
		out, err = run(ctx, t, args...)
		return err
	})
	return out, err
}
