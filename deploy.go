package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"

	"gennix/internal/app"
	"gennix/internal/configs"
	"gennix/internal/deploy"
	"gennix/internal/flow"
)

// cliUI: progress on stderr, sudo and the keep question in the terminal.
func cliUI() flow.UI {
	return flow.UI{Out: os.Stderr, Confirm: deploy.AskKeep(deploy.Input, os.Stderr)}
}

// runDeploy: gennix apply (see internal/flow for the steps).
func runDeploy(ctx context.Context, a *app.App, store *configs.Store, args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	var o flow.Options
	fs.BoolVar(&o.TrialOnly, "test", false, "keep the new system only until the next reboot (no boot menu entry)")
	fs.BoolVar(&o.BootTest, "boot-test", false, "also boot the configuration in a headless VM before activating")
	fs.BoolVar(&o.Advanced, "advanced", false, "allow risky changes (lost admin rights, changed stateVersion, …) after showing them")
	fs.BoolVar(&o.Dry, "dry", false, "run every check and show the privileged commands, but change nothing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return flow.Deploy(ctx, a, store, o, cliUI())
}

// runRollback switches the running system back to an earlier generation, with
// the same trial and watchdogs as a deploy.
func runRollback(args []string) error {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	dry := fs.Bool("dry", false, "show what would run, change nothing")
	trialOnly := fs.Bool("test", false, "go back only until the next reboot")
	if err := fs.Parse(args); err != nil {
		return err
	}
	gens, err := deploy.Generations()
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "System generations (newest first; each is an entry in the boot menu):")
	fmt.Fprint(os.Stderr, deploy.FormatGenerations(gens, 10))
	n := 0
	if fs.NArg() > 0 {
		if n, err = strconv.Atoi(fs.Arg(0)); err != nil || n <= 0 {
			return fmt.Errorf("usage: gennix rollback [generation number]")
		}
	}
	g, err := deploy.PickGeneration(gens, n)
	if err != nil {
		return err
	}
	if g.Running {
		return fmt.Errorf("generation %d is what runs now", g.Number)
	}
	fmt.Fprintf(os.Stderr, "\nGo back to generation %d (%s)? It is tried first, like a deploy, and becomes a new\n"+
		"generation at the top of the boot menu (a copy of %d). Type \"yes\": ", g.Number, g.When.Format("2006-01-02 15:04"), g.Number)
	if *dry {
		fmt.Fprintln(os.Stderr, "yes (dry run)")
	} else if deploy.Ask(deploy.Input) != "yes" {
		return fmt.Errorf("not confirmed; nothing changed")
	}
	pv := deploy.MakePreview(g.Path)
	fmt.Fprint(os.Stderr, flow.Indent(pv.String()))
	return flow.Activate(g.Path, pv, *dry, *trialOnly, cliUI(), func() {
		fmt.Fprintf(os.Stderr, "\n✓ Back on generation %d; it is the default at boot.\n", g.Number)
		if pv.RebootKernel {
			fmt.Fprintln(os.Stderr, "  Its kernel differs: reboot to start it.")
		}
	})
}

// runActivate activates an already built system (a store path) with the same
// trial / watchdog / keep steps as apply. It exists for the end-to-end deploy
// tests, which boot a VM and activate prebuilt systems in it.
func runActivate(args []string) error {
	fs := flag.NewFlagSet("activate", flag.ContinueOnError)
	trialOnly := fs.Bool("test", false, "keep the new system only until the next reboot")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: gennix activate [-test] <system store path>")
	}
	sys := fs.Arg(0)
	pv := deploy.MakePreview(sys)
	fmt.Fprint(os.Stderr, pv.String())
	if pv.AlreadyRunning {
		if *trialOnly {
			return nil
		}
		return flow.MakeDefault(sys, false, cliUI())
	}
	return flow.Activate(sys, pv, false, *trialOnly, cliUI(), func() {})
}

// runUpgrade: gennix update / gennix upgrade (see internal/flow/upgrade.go).
func runUpgrade(ctx context.Context, a *app.App, store *configs.Store, major bool, args []string) error {
	name := "update"
	if major {
		name = "upgrade"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	o := flow.UpgradeOptions{Major: major}
	fs.BoolVar(&o.Check, "check", false, "only report what would change; nothing is saved or deployed")
	fs.BoolVar(&o.Dry, "dry", false, "run every check and show the privileged commands, but change nothing")
	fs.BoolVar(&o.Advanced, "advanced", false, "allow risky changes after showing them")
	fs.BoolVar(&o.Yes, "yes", false, "do not ask before saving (the trial still asks before keeping)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if a.SystemConfig == "" {
		return fmt.Errorf("no configuration selected; pick one with: gennix use <name>")
	}
	ui := cliUI()
	ui.Ask = func(q string) bool {
		fmt.Fprintf(os.Stderr, "\n%s Type \"yes\": ", q)
		return deploy.Ask(deploy.Input) == "yes"
	}
	return flow.Upgrade(ctx, a, store, o, ui)
}
