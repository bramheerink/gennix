// gennix is a config builder for NixOS: build and test your system
// configuration without learning the Nix language, then deploy it. Use it from
// the command line, as a TUI, or let an agent drive it through MCP.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"

	"gennix/internal/app"
	"gennix/internal/buildinfo"
	"gennix/internal/configs"
	"gennix/internal/deploy"
	"gennix/internal/mcpserver"
	"gennix/internal/nixos"
	"gennix/internal/pkgindex"
	"gennix/internal/settings"
	"gennix/internal/ui"
	"gennix/internal/workspace"
)

var version = buildinfo.String()

func usage() {
	fmt.Fprint(os.Stderr, `Usage: gennix [flags] <command> [arguments]

gennix builds NixOS configurations. Nothing on your system changes until you
deploy one with "gennix apply".

Configurations (stored in ~/nixos/<name>, each with its own version history)
  status [--fresh|--json]     does the running system match this configuration (needs a rebuild?)
  configs                     list configurations (selected, deployed, running)
  new <name>                  new configuration based on your current system
  new <name> --from <config>  new configuration as a copy of another one
  new <name> --clean          new clean, minimal configuration (keeps this machine's hardware setup)
  adopt <source> <name> [--host x]
                              new configuration from someone else's (dir, file, github:owner/repo),
                              made to fit this machine: your hardware, host name, stateVersion and user
  adopt root@host:/etc/nixos <name>
                              take over another machine's own configuration over SSH; it is
                              deployed there (see: target)
  target [root@host | local]   where the configuration is deployed: this machine, or another one as
                              root over SSH (built here, tried there with the same automatic way back)
  use <name>                  select the configuration that commands work on
  -c <name> <command>         run one command on another configuration ("system" = the running one, read-only)

Understand (read-only)
  overview                    what your config sets, per file, in plain language
  explain <option>            what a setting does, its real value, and where it is set
  inspect <dir|file|github:o/r> what a configuration (e.g. someone else's) does for you, in plain language,
                              and how it differs from yours. It is only read, never run.
  option list [cat] [group]   browse all ~26,000 NixOS options by category
  option search <words…>      search all NixOS options
  option info <option>        docs, type and default of one option
  help secrets                why a password in a setting is readable by everyone, and the safe ways
  version                     which gennix this is (version, build, date)
  settings [set <name> on|off] gennix's own settings (e.g. confirm-readable)
  pkg search <words…>         search software (with descriptions)
  pkg info <name>             version, description and homepage
  pkg list                    installed software
  verify                      is your whole configuration valid? (syntax + full evaluation)

Build (in the selected configuration; every change is verified and saved as a version)
  set <option> <value>        set an option; the value is JSON, otherwise text
                                set services.openssh.enable true
                                set time.timeZone America/New_York
                                set networking.firewall.allowedTCPPorts '[22,443]'
  unset <option>              remove an option (the NixOS default applies again)
  pkg add <name…>             install software
  pkg rm <name…>              remove software
  -n <command>                dry run: only show the change
  -advanced <command>         allow changing Advanced settings (boot loader, disks, sudo, kernel, …)

Collections (named sets of software and settings, copied onto a configuration)
  collection list             your collections (~/nixos/collections)
  collection show <name>      what a collection holds
  collection save <name> [-title T] [-desc D] [-replace] (-all | <option>… pkg:<name>…)
                              make a collection from this configuration
  collection apply <name> [-take <option>]…
                              copy a collection into this configuration (asks nothing
                              by itself: other values are kept unless you -take them)

Versions
  history                     recent versions
  show <version>              what a version changed
  restore <version>           go back to a version (saved as a new version)
  undo                        go back to the version before the latest one
  trust                       allow checking an adopted configuration after you reviewed it
  save ["message"]            save your own edits to the files (made outside gennix) as a version
  discard                     throw away unsaved edits (asks first)

Try and deploy
  vm [-reset]                 boot the configuration in a throwaway VM (password: gennix)
  build                       build the complete system without activating it
  apply [--test] [--boot-test] [--dry] [--advanced]
                              deploy: syntax → evaluation → full build → (boot test) → activate;
                              nothing changes unless every step succeeds. --test: until reboot
  update [--check] [--dry]    install the newest NixOS of your release (security fixes): checked, built,
                              tried and kept like apply; root's channel follows once it is kept
  upgrade [--check] [--dry]   move to the next NixOS release (e.g. 26.11 → 27.05): renamed options are
                              renamed, the release notes that concern you are shown, Home Manager
                              moves along, stateVersion stays. --check: only report, change nothing
  rollback [N] [--test]        go back to an earlier system generation (tried first, like a deploy);
                              for a configuration deployed to another machine: that machine's generations
  boottest                    boot the configuration headless in a VM and check that it comes up
                              (no failed services; screenshot of the login screen for desktops)

Home (your own programs and dotfiles, with Home Manager)
  home init [user]            set up Home Manager (matching your NixOS release) with a home.nix
  home <command>              run set, unset, pkg, option, … on your home instead of the system,
                                e.g. gennix home set programs.git.enable true

Flakes
  flake init                  convert the configuration to a flake (same NixOS version, every setting checked)
  flake update                update NixOS and the other inputs, verify, keep the old lock if it fails

Other
  export <dir>                copy your complete configuration to a directory
  refresh                     refresh the package and option catalogues
  tui                         interactive TUI (the default without a command)
  mcp                         MCP server on stdio, for agents

Flags:
`)
	flag.PrintDefaults()
}

func main() {
	nixpkgs := flag.String("nixpkgs", "", "path to nixpkgs (default: <nixpkgs> from NIX_PATH)")
	channel := flag.String("channel", pkgindex.DefaultChannel(), "channel for the package and option catalogues")
	name := flag.String("c", "", `configuration to work on (default: the selected one; "system" = the running system, read-only)`)
	path := flag.String("config", os.Getenv("GENNIX_CONFIG"), "path to a configuration.nix (advanced; overrides -c)")
	dry := flag.Bool("n", false, "dry run: only show what would change")
	advanced := flag.Bool("advanced", false, "allow changing Advanced settings (boot loader, file systems, sudo, …)")
	confirmReadable := flag.Bool("confirm-readable", false, "you agree that text typed into settings is readable by every user (no question; see: gennix settings)")
	flag.Usage = usage
	flag.Parse()

	store := configs.Open()
	a := &app.App{Nixpkgs: *nixpkgs, Channel: *channel, DryRun: *dry, Advanced: *advanced,
		ConfirmReadable: settings.Load().ConfirmReadable, ReadableOK: *confirmReadable}
	var cfgErr error
	switch {
	case *path != "":
		a.SystemConfig, cfgErr = filepath.Abs(*path)
		// a file inside an adopted, unreviewed configuration stays unreviewed
		for d := filepath.Dir(a.SystemConfig); d != "/" && d != "."; d = filepath.Dir(d) {
			if b, err := os.ReadFile(filepath.Join(d, configs.UnreviewedFile)); err == nil {
				a.Untrusted = strings.TrimSpace(string(b)) + " (" + d + ")"
				break
			}
		}
		a.ConfigName = a.SystemConfig
	case *name == "system":
		a.SystemConfig, a.ConfigName = nixos.ConfigPath(), "system"
	case *name != "":
		var c configs.Config
		if c, cfgErr = store.Get(*name); cfgErr == nil {
			a.Select(c)
		}
	default:
		var c configs.Config
		if c, cfgErr = store.Current(); cfgErr == nil {
			a.Select(c)
		}
	}

	// started from the TUI (deploy, VM): it stepped aside because sudo and the
	// keep question need the terminal; say so, and wait before returning so
	// the outcome can be read
	fromTUI := os.Getenv("GENNIX_FROM_TUI") != ""
	if fromTUI {
		fmt.Fprintf(os.Stderr, "\n── gennix · %s ──\nThe gennix screen steps aside while this runs: sudo asks for your\npassword here, and you answer here. You return to gennix afterwards.\n\n", strings.Join(flag.Args(), " "))
	}
	err := run(a, store, cfgErr, flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, "gennix:", err)
	}
	if fromTUI {
		fmt.Fprint(os.Stderr, "\nPress Enter to return to gennix… ")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	if err != nil {
		os.Exit(1)
	}
}

func listConfigs(store *configs.Store) (string, error) {
	list, cur, err := store.List()
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "No configurations yet. Create one:\n" +
			"  gennix new <name>                 start from your current system\n" +
			"  gennix new <name> --clean         start from a clean, minimal configuration\n", nil
	}
	running, runningVer := deploy.RunningConfig()
	var b strings.Builder
	for _, c := range list {
		mark := "  "
		if c.Name == cur {
			mark = "▸ "
		}
		state := ""
		if c.Deployed != nil {
			state = fmt.Sprintf("  deployed %s (version %s)", c.Deployed.When.Local().Format("2006-01-02 15:04"), c.Deployed.Version)
		}
		if c.Name == running {
			state += fmt.Sprintf("  ← running (version %s)", runningVer)
		}
		kind := "channel"
		if _, err := os.Stat(filepath.Join(c.Dir, "flake.nix")); err == nil {
			kind = "flake"
		}
		fmt.Fprintf(&b, "%s%-20s %-9s %-10s %s%s\n", mark, c.Name, workspace.Head(c.Dir), kind, c.From, state)
	}
	fmt.Fprintf(&b, "\n▸ = selected (gennix use <name>) · stored in %s\n", store.Root)
	return b.String(), nil
}

func run(a *app.App, store *configs.Store, cfgErr error, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cmd, rest := "tui", args
	if len(args) > 0 {
		cmd, rest = args[0], args[1:]
	}
	// -advanced and -n also work after the command (apply has its own flags)
	if cmd != "apply" && cmd != "deploy" {
		kept := rest[:0:0]
		for _, r := range rest {
			switch r {
			case "-advanced", "--advanced":
				a.Advanced = true
			case "-n", "--dry-run":
				a.DryRun = true
			case "-confirm-readable", "--confirm-readable":
				a.ReadableOK = true
			default:
				kept = append(kept, r)
			}
		}
		rest = kept
	}
	need := func(n int, form string) error {
		if len(rest) < n {
			return fmt.Errorf("usage: gennix %s", form)
		}
		return nil
	}
	// in the Home layer, hints in messages name the home commands
	homeify := func(s string) string {
		if !a.Home {
			return s
		}
		for _, c := range []string{"option search", "option list", "option info", "set ", "unset "} {
			s = strings.ReplaceAll(s, "gennix "+c, "gennix home "+c)
		}
		return s
	}
	out := func(s string, err error) error {
		s = homeify(s)
		if err != nil {
			err = fmt.Errorf("%s", homeify(err.Error()))
		}
		if err == nil {
			fmt.Print(s)
			if !strings.HasSuffix(s, "\n") {
				fmt.Println()
			}
		}
		return err
	}
	busy := func(s string) {
		if a.DryRun && strings.HasPrefix(s, "Changing") {
			s = "Dry run: showing the change, nothing is written…"
		}
		fmt.Fprintln(os.Stderr, s)
	}

	// commands that do not need a selected configuration
	switch cmd {
	case "rollback":
		if cfgErr == nil && a.Remote != "" {
			return runRemoteRollback(ctx, a, rest)
		}
		return runRollback(rest)
	case "activate":
		return runActivate(rest)
	case "status":
		fresh := len(rest) > 0 && (rest[0] == "--fresh" || rest[0] == "-fresh")
		if len(rest) > 0 && (rest[0] == "--json" || rest[0] == "-json") {
			j, _ := json.MarshalIndent(a.Drift(ctx, false), "", "  ")
			fmt.Println(string(j))
			return nil
		}
		busy("Comparing your configuration with the running system…")
		fmt.Print(a.DriftText(ctx, fresh))
		return nil
	case "configs", "list":
		return out(listConfigs(store))
	case "use":
		if err := need(1, "use <name>"); err != nil {
			return err
		}
		if err := store.Use(rest[0]); err != nil {
			return err
		}
		fmt.Printf("Now working on configuration %q.\n", rest[0])
		return nil
	case "new", "init":
		fs := flag.NewFlagSet("new", flag.ContinueOnError)
		from := fs.String("from", "system", `start from "system" (the current system) or the name of another configuration`)
		clean := fs.Bool("clean", false, "start from a clean, minimal configuration")
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			return fmt.Errorf("usage: gennix new <name> [--from system|<config>] [--clean]")
		}
		newName := rest[0]
		if err := fs.Parse(rest[1:]); err != nil {
			return err
		}
		var c configs.Config
		var err error
		switch {
		case *clean:
			c, err = store.NewClean(newName)
		case *from == "system":
			c, err = store.NewFromSystem(newName)
		default:
			c, err = store.NewFrom(newName, *from)
		}
		if err != nil {
			return err
		}
		fmt.Printf("Created configuration %q (%s) in %s and selected it.\n", c.Name, c.From, c.Dir)
		fmt.Print(app.SecretsNote(c.Secrets))
		fmt.Print(app.PlainSecretsNote(c.Main(), c.Dir))
		fmt.Println("Nothing on your system has changed. Build it with set / pkg add / the TUI, try it with")
		fmt.Println("gennix vm, and deploy it with gennix apply.")
		if *clean {
			fmt.Println("\nA clean configuration only has the basics (boot loader, host name, your user).")
			fmt.Println("Try it in a VM before you deploy it.")
		}
		return nil
	case "adopt":
		fs := flag.NewFlagSet("adopt", flag.ContinueOnError)
		host := fs.String("host", "", "the machine, for a flake that configures several")
		if len(rest) < 2 || strings.HasPrefix(rest[0], "-") || strings.HasPrefix(rest[1], "-") {
			return fmt.Errorf("usage: gennix adopt <directory | file | github:owner/repo | git URL | root@host:/etc/nixos> <name> [--host machine]")
		}
		if err := fs.Parse(rest[2:]); err != nil {
			return err
		}
		busy("Adopting " + rest[0] + " as configuration " + rest[1] + " (nothing on your system changes)…")
		s, err := a.Adopt(ctx, store, rest[0], rest[1], *host, false)
		if err != nil || a.Untrusted == "" {
			return out(s, err)
		}
		fmt.Print(s)
		return out(askTrust(ctx, a, store))
	case "target":
		if cfgErr != nil {
			return cfgErr
		}
		if len(rest) == 0 {
			if a.Remote == "" {
				fmt.Printf("Configuration %s is deployed to this machine.\n", a.ConfigName)
			} else {
				fmt.Printf("Configuration %s is deployed to %s.\n", a.ConfigName, a.Remote)
			}
			return nil
		}
		busy("Checking that root can log in there with your key…")
		return out(a.SetTarget(ctx, store, rest[0]))
	case "settings":
		if len(rest) == 0 {
			fmt.Print(settings.Show())
			return nil
		}
		if len(rest) != 3 || rest[0] != "set" {
			return fmt.Errorf("usage: gennix settings [set <name> on|off]")
		}
		if err := settings.Set(rest[1], rest[2]); err != nil {
			return err
		}
		fmt.Print(settings.Show())
		return nil
	case "version", "--version", "-version":
		fmt.Println("gennix " + buildinfo.String())
		return nil
	case "help", "-h", "--help":
		if len(rest) > 0 && rest[0] == "secrets" {
			fmt.Print(app.SecretsHelp)
			return nil
		}
		usage()
		return nil
	case "home":
		if len(rest) > 0 && rest[0] == "init" {
			u := ""
			if len(rest) > 1 {
				u = rest[1]
			}
			busy("Setting up Home Manager for configuration " + a.ConfigName + " (downloads the matching release once)…")
			return out(a.HomeInit(ctx, u))
		}
		if len(rest) == 0 {
			return fmt.Errorf("usage: gennix home init [user] | gennix home <set|unset|pkg|option|…>")
		}
		// the same commands, on the Home layer
		a.Home = true
		return run(a, store, cfgErr, rest)
	case "inspect":
		fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
		host := fs.String("host", "", "the machine to inspect, for a flake that configures several")
		if len(rest) == 0 {
			return fmt.Errorf("usage: gennix inspect <directory | file | github:owner/repo | git URL> [--host name]")
		}
		if err := fs.Parse(rest[1:]); err != nil {
			return err
		}
		busy("Reading " + rest[0] + " (nothing is run)…")
		return out(a.Inspect(ctx, rest[0], *host))
	case "flake":
		if err := need(1, "flake init | flake update"); err != nil {
			return err
		}
		switch rest[0] {
		case "init":
			busy("Converting configuration " + a.ConfigName + " to a flake (pins the same NixOS, checks every setting)…")
			return out(a.FlakeInit(ctx))
		case "update":
			busy("Updating the flake inputs and verifying…")
			return out(a.FlakeUpdate(ctx))
		}
		return fmt.Errorf("unknown flake command %q", rest[0])
	case "refresh", "update-packages":
		busy("Downloading catalogues for " + a.Channel + "…")
		return out(a.Refresh(ctx))
	case "mcp":
		return mcpserver.Run(ctx, a, store, version)
	case "tui":
		m, err := ui.New(a, store)
		if err != nil {
			return err
		}
		_, err = tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
		return err
	}
	if cfgErr != nil {
		// catalogue lookups work without a configuration
		if !(cmd == "option" || cmd == "inspect" || (cmd == "collection" && len(rest) > 0 && (rest[0] == "list" || rest[0] == "show")) || (cmd == "pkg" && len(rest) > 0 && (rest[0] == "search" || rest[0] == "s" || rest[0] == "info"))) {
			return cfgErr
		}
	}

	switch cmd {
	// --- understand
	case "overview", "show-config":
		return out(a.Overview())
	case "explain":
		if err := need(1, "explain <option>"); err != nil {
			return err
		}
		busy("Evaluating NixOS…")
		return out(a.Explain(ctx, rest[0]))
	case "option", "opt":
		if err := need(1, "option list|search|info|choices …"); err != nil {
			return err
		}
		switch rest[0] {
		case "list", "ls", "categories":
			return out(a.Categories(ctx, rest[1:]))
		case "search", "s":
			if len(rest) < 2 {
				return fmt.Errorf("usage: gennix option search <words…>")
			}
			return out(a.SearchOptions(ctx, strings.Join(rest[1:], " "), 25))
		case "info":
			if len(rest) != 2 {
				return fmt.Errorf("usage: gennix option info <option>")
			}
			return out(a.OptionInfo(ctx, rest[1]))
		case "choices", "values":
			if len(rest) < 2 {
				return fmt.Errorf("usage: gennix option choices <option> [filter words]")
			}
			return out(a.ChoicesText(ctx, rest[1], strings.Join(rest[2:], " "), 60))
		}
		return fmt.Errorf("unknown option command %q", rest[0])
	case "verify", "check":
		busy("Verifying the configuration…")
		s, ok, err := a.Verify(ctx)
		if err := out(s, err); err != nil {
			return err
		}
		if !ok {
			os.Exit(2)
		}
		return nil

	// --- build
	case "set":
		if err := need(2, "set <option> <value>"); err != nil {
			return err
		}
		raw := strings.Join(rest[1:], " ")
		var v any
		if json.Unmarshal([]byte(raw), &v) != nil {
			v = raw // not valid JSON: treat it as text
		}
		// every other check first; then, for typed text, the question
		if err := a.Check(ctx, app.Change{Option: rest[0], Value: v}); app.IsReadableError(err) && isTerminal() {
			fmt.Fprintf(os.Stderr, "%s\nType \"yes\" to write it anyway: ", app.ReadableNote)
			if deploy.Ask(deploy.Input) != "yes" {
				return fmt.Errorf("not confirmed; nothing changed")
			}
			a.ReadableOK = true
		}
		busy("Changing and verifying…")
		return out(a.SetOption(ctx, rest[0], v))
	case "unset":
		if err := need(1, "unset <option>"); err != nil {
			return err
		}
		busy("Changing and verifying…")
		return out(a.UnsetOption(ctx, rest[0]))
	case "pkg":
		if err := need(1, "pkg search|info|list|add|rm …"); err != nil {
			return err
		}
		sub, names := rest[0], rest[1:]
		switch sub {
		case "list", "ls":
			return out(a.ListPackages(ctx))
		case "search", "s":
			if len(names) == 0 {
				return fmt.Errorf("usage: gennix pkg search <words…>")
			}
			return out(a.SearchPackages(ctx, strings.Join(names, " "), 25))
		case "info":
			if len(names) != 1 {
				return fmt.Errorf("usage: gennix pkg info <name>")
			}
			return out(a.PackageInfo(ctx, names[0]))
		case "add", "install":
			if len(names) == 0 {
				return fmt.Errorf("usage: gennix pkg add <name…>")
			}
			busy("Changing and verifying…")
			return out(a.EditPackages(ctx, names, nil))
		case "rm", "remove":
			if len(names) == 0 {
				return fmt.Errorf("usage: gennix pkg rm <name…>")
			}
			busy("Changing and verifying…")
			return out(a.EditPackages(ctx, nil, names))
		}
		return fmt.Errorf("unknown pkg command %q", sub)

	case "collection", "collections":
		return runCollection(ctx, a, rest, out, busy)

	// --- versions
	case "history", "log":
		return out(a.History(20))
	case "show":
		if err := need(1, "show <version>"); err != nil {
			return err
		}
		return out(a.ShowVersion(rest[0]))
	case "restore":
		if err := need(1, "restore <version>"); err != nil {
			return err
		}
		busy("Restoring and verifying…")
		return out(a.Restore(ctx, rest[0]))
	case "undo":
		busy("Undoing and verifying…")
		return out(a.Undo(ctx))
	case "trust":
		if a.Untrusted == "" {
			return out(fmt.Sprintf("Configuration %s is not an unreviewed adopted configuration; nothing to do.\n", a.ConfigName), nil)
		}
		return out(askTrust(ctx, a, store))
	case "save":
		busy("Checking your edits…")
		return out(a.Save(ctx, strings.Join(rest, " ")))
	case "discard":
		dirty, err := workspace.Dirty(a.Dir())
		if err != nil {
			return err
		}
		if len(dirty) == 0 {
			return out("Nothing to throw away: every file matches the latest version.\n", nil)
		}
		fmt.Fprintf(os.Stderr, "Throw away your unsaved edits to %s? This cannot be undone. Type \"yes\": ", strings.Join(dirty, ", "))
		if deploy.Ask(deploy.Input) != "yes" {
			return fmt.Errorf("not confirmed; nothing changed")
		}
		return out(a.Discard())

	// --- try and deploy
	case "vm":
		fs := flag.NewFlagSet("vm", flag.ContinueOnError)
		reset := fs.Bool("reset", false, "start with a clean VM disk")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		busy("Building a VM from configuration " + a.ConfigName + " (the first time can take a while)…")
		script, err := workspace.BuildVM(ctx, a.Target(ctx), os.Stderr)
		if err != nil {
			return err
		}
		busy("Starting the VM. Log in with your own user name, password: gennix")
		return workspace.RunVM(script, *reset)
	case "apply", "deploy":
		return runDeploy(ctx, a, store, rest)
	case "update":
		return runUpgrade(ctx, a, store, false, rest)
	case "upgrade":
		return runUpgrade(ctx, a, store, true, rest)
	case "build":
		busy("Building the complete system of configuration " + a.ConfigName + " (nothing is activated)…")
		sys, err := workspace.Build(ctx, a.Target(ctx), workspace.Head(a.Dir()), os.Stderr)
		if err != nil {
			return err
		}
		fmt.Println("✓ built", sys)
		return nil
	case "boottest", "boot-test":
		busy("Booting configuration " + a.ConfigName + " in a headless VM (build + boot, a few minutes)…")
		r, err := workspace.BootTest(ctx, a.Target(ctx), os.Stderr)
		if err != nil {
			return err
		}
		fmt.Print(r.String())
		return nil

	// --- other
	case "export":
		if err := need(1, "export <dir>"); err != nil {
			return err
		}
		copied, err := workspace.Copy(a.Dir(), rest[0], false)
		if err != nil {
			return err
		}
		fmt.Printf("Exported %d files to %s\n", len(copied), rest[0])
		return nil
	}
	usage()
	return fmt.Errorf("unknown command %q", cmd)
}

// askTrust asks a person to allow evaluating an adopted configuration.
func askTrust(ctx context.Context, a *app.App, store *configs.Store) (string, error) {
	fmt.Fprintf(os.Stderr, "\nConfiguration %s came from %s. Checking it runs its Nix code with your\n"+
		"permissions (it could read your files). Read what it does first: gennix inspect %s\n"+
		"Allow gennix to check and build it? Type \"yes\": ", a.ConfigName, a.Untrusted, a.Dir())
	if deploy.Ask(deploy.Input) != "yes" {
		return fmt.Sprintf("Not allowed yet; allow it later with: gennix -c %s trust\n", a.ConfigName), nil
	}
	return a.Trust(ctx, store)
}

// isTerminal: a person can answer a question on stdin.
func isTerminal() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
