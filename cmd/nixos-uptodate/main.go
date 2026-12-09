// nixos-uptodate tells whether the running NixOS system is what its
// configuration builds now: does it need a rebuild, or a restart?
//
// It evaluates the configuration the way nixos-rebuild does (a flake in
// /etc/nixos, or <nixpkgs/nixos> with NIX_PATH), read-only and without root:
// nothing is built or written. The store path it would build is compared
// with /run/current-system, the default boot entry and /run/booted-system.
//
// Exit codes: 0 up to date · 1 a rebuild is needed · 2 a restart is
// needed, or the system only runs until the next restart · 3 unknown.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gennix/internal/drift"
	"gennix/internal/nixexpr"
)

func main() {
	flake := flag.String("flake", "", "flake reference, e.g. /etc/nixos or /etc/nixos#myhost (default: /etc/nixos when it has a flake.nix)")
	fresh := flag.Bool("fresh", false, "evaluate again instead of using the last answer (kept up to an hour)")
	asJSON := flag.Bool("json", false, "print the answer as JSON")
	quiet := flag.Bool("q", false, "print nothing; only the exit code")
	offline := flag.Bool("offline", false, "do not ask channels.nixos.org whether a newer NixOS release exists")
	var include multi
	flag.Var(&include, "I", "add a path to the Nix search path, as for nixos-rebuild (repeatable)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: nixos-uptodate [-flake REF] [-I PATH]… [-fresh] [-json] [-q]\n\n"+
			"Does the running NixOS system match what its configuration builds now?\n"+
			"Evaluates without building and without root, like nixos-rebuild would.\n\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExit codes: 0 up to date · 1 rebuild needed · 2 restart needed (or only until restart) · 3 unknown\n")
	}
	flag.Parse()

	src, note := source(*flake, include)
	s := drift.Compare(context.Background(), src, *fresh)
	if strings.Contains(s.Error, "does not provide attribute") {
		s.Error = "the flake has no nixosConfigurations for this name; pass -flake REF#<name>"
	}
	if !*offline && s.Running != "" {
		var u *drift.Update
		var err error
		if src.Kind == "flake" {
			u, err = drift.FlakeUpdate(context.Background(), src.Dir, *fresh)
		} else if p := find("nixpkgs", src.Args); p != "" {
			u, err = drift.ChannelUpdate(context.Background(), realpath(p), *fresh)
		}
		s.Updates = u
		if err != nil {
			s.UpdateError = err.Error()
		}
	}
	switch {
	case *quiet:
	case *asJSON:
		j, _ := json.MarshalIndent(s, "", "  ")
		fmt.Println(string(j))
	default:
		fmt.Print(text(s, src, note))
	}
	os.Exit(exitCode(s.State))
}

// source: what nixos-rebuild would evaluate here.
func source(flake string, include []string) (drift.Source, string) {
	var args []string
	for _, i := range include {
		args = append(args, "-I", i)
	}
	if flake == "" {
		if _, err := os.Stat("/etc/nixos/flake.nix"); err == nil {
			flake = "/etc/nixos"
		}
	}
	if flake != "" {
		ref, host, _ := strings.Cut(flake, "#")
		if host == "" {
			host, _ = os.Hostname() // as nixos-rebuild: the machine's name
		}
		dir := ref
		if r, err := filepath.EvalSymlinks(ref); err == nil {
			ref, dir = r, r
		}
		return drift.Source{
			Kind:        "flake",
			Installable: fmt.Sprintf("%s#nixosConfigurations.%s.config.system.build.toplevel", ref, nixexpr.Quote(host)),
			Args:        args,
			Dir:         dir,
		}, "flake " + ref + "#" + host
	}
	cfg := find("nixos-config", args)
	if cfg == "" {
		return drift.Source{Kind: "channel", Expr: "(import <nixpkgs/nixos> { }).config.system.build.toplevel", Args: args}, "no configuration found (nixos-config in NIX_PATH)"
	}
	note := "channel configuration " + cfg
	if user := find("nixpkgs", args); strings.Contains(user, "/.nix-defexpr/") || strings.Contains(user, "/per-user/") && !strings.Contains(user, "/per-user/root/") {
		note += "\n  note: your NIX_PATH uses your own nixpkgs channel (" + user + "); sudo nixos-rebuild uses root's"
	}
	return drift.Source{
		Kind: "channel",
		Expr: "(import <nixpkgs/nixos> { }).config.system.build.toplevel",
		Args: args,
		Dir:  filepath.Dir(cfg),
	}, note
}

func find(name string, args []string) string {
	out, err := exec.Command("nix-instantiate", append([]string{"--find-file", name}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func text(s drift.Status, src drift.Source, note string) string {
	var b strings.Builder
	icon := map[string]string{drift.Current: "✓", drift.Restart: "↻", drift.NextBoot: "↻", drift.Testing: "⟳", drift.Built: "⟳", drift.Behind: "⟳"}[s.State]
	if icon == "" {
		icon = "?"
	}
	msg := s.Message
	if s.State == drift.Behind {
		msg = "your configuration differs from what runs: rebuild to apply it"
	}
	fmt.Fprintf(&b, "%s %s\n", icon, msg)
	if s.Error != "" {
		fmt.Fprintf(&b, "  why: %s\n", s.Error)
	}
	row := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "  %-9s %s\n", k, v)
		}
	}
	row("checked", note)
	row("running", s.Running)
	if s.Default != s.Running {
		row("default", s.Default+"  (starts at the next restart)")
	}
	if s.Booted != s.Running {
		row("booted", s.Booted)
	}
	if s.Wanted != "" && s.Wanted != s.Running {
		row("builds", s.Wanted)
	}
	if u := s.Updates; u != nil {
		if u.Available {
			fmt.Fprintf(&b, "⬆ a newer %s release is out: %s\n", u.Channel, u.How)
		} else {
			fmt.Fprintf(&b, "✓ the newest %s release\n", u.Channel)
		}
	}
	switch s.State {
	case drift.Behind, drift.Built:
		b.WriteString("\nApply: sudo nixos-rebuild switch\n")
	case drift.Testing:
		b.WriteString("\nKeep it after a restart: sudo nixos-rebuild switch (or boot)\n")
	case drift.Restart, drift.NextBoot:
		b.WriteString("\nRestart the computer when it suits you.\n")
	}
	if s.Cached {
		b.WriteString("(from the last check; -fresh checks again)\n")
	}
	return b.String()
}

func exitCode(state string) int {
	switch state {
	case drift.Current:
		return 0
	case drift.Behind, drift.Built:
		return 1
	case drift.Restart, drift.NextBoot, drift.Testing:
		return 2
	}
	return 3
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func realpath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
