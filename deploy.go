package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gennix/internal/app"
	"gennix/internal/configs"
	"gennix/internal/deploy"
	"gennix/internal/workspace"
)

// runDeploy is the deploy state machine. Nothing on the system changes unless
// every step passes, and what gets activated is exactly the system that was
// built and checked (its store path; nothing is re-evaluated as root).
//
//	saved? → check → build → (boot test) → guards → preview → trial (watchdogs) → keep
func runDeploy(ctx context.Context, a *app.App, store *configs.Store, args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	trialOnly := fs.Bool("test", false, "keep the new system only until the next reboot (no boot menu entry)")
	bootTest := fs.Bool("boot-test", false, "also boot the configuration in a headless VM before activating")
	advanced := fs.Bool("advanced", false, "allow risky changes (lost admin rights, changed stateVersion, …) after showing them")
	dry := fs.Bool("dry", false, "run every check and show the privileged commands, but change nothing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	say := func(format string, v ...any) { fmt.Fprintf(os.Stderr, format+"\n", v...) }
	fail := func(format string, v ...any) error {
		return fmt.Errorf(format+"\nNothing on your system was changed.", v...)
	}

	say("Deploying configuration %q", a.ConfigName)

	// What gets deployed must be a saved version: then the version recorded in
	// the system (and shown by gennix configs / rollback) is exactly what runs.
	rev := ""
	if a.ConfigName != "system" {
		if err := workspace.Clean(a.Dir()); err != nil {
			return fail("%v", err)
		}
		rev = workspace.Head(a.Dir())
		say("%s", indent(sinceRunning(a, rev)))
	}

	say("\n[1/6] Checking the configuration (syntax, full evaluation, every value forced)…")
	report, ok, err := a.Verify(ctx)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Print(report)
		return fail("The configuration is not valid.")
	}
	say("      ✓ valid")

	say("\n[2/6] Building the complete system (no root needed)…")
	var buildLog bytes.Buffer
	sys, err := workspace.Build(ctx, a.Target(ctx), deploy.RevisionFor(a.ConfigName, rev), &buildLog)
	if err != nil {
		fmt.Fprint(os.Stderr, a.Diagnose(ctx, buildLog.String()))
		return fail("Building the system failed.")
	}
	say("      ✓ %s", sys)

	if *bootTest {
		say("\n[2b]  Booting it in a headless VM…")
		r, err := workspace.BootTest(ctx, a.Target(ctx), os.Stderr)
		if err != nil {
			return fail("%v", err)
		}
		fmt.Fprint(os.Stderr, r.String())
		if !r.OK() {
			return fail("The configuration did not come up cleanly in the VM.")
		}
	}

	say("\n[3/6] Safety checks against this machine (lockout, disks, boot loader)…")
	facts, err := deploy.ReadFacts(ctx, a.Target(ctx))
	if err != nil {
		return fail("%v", err)
	}
	findings := deploy.Guards(facts, deploy.RunningStateVersion())
	if f := deploy.BootSpace(sys); f != nil {
		findings = append(findings, *f)
	}
	for _, f := range findings {
		say("      %s", f)
	}
	if deploy.Blocked(findings, *advanced) {
		hint := ""
		if !deploy.Blocked(findings, true) {
			hint = "\nIf you are sure about these risks, deploy with --advanced."
		}
		return fail("Deploying this would risk locking you out or an unbootable machine.%s", hint)
	}

	say("\n[4/6] Comparing with the running system…")
	pv := deploy.MakePreview(sys)
	fmt.Fprint(os.Stderr, indent(pv.String()))
	if pv.AlreadyRunning {
		if *trialOnly {
			return nil // --test never touches the boot menu
		}
		return makeDefault(sys, *dry)
	}
	return activate(sys, pv, *dry, *trialOnly, func() {
		say("\n✓ Configuration %q (version %s) is now running and is the default at boot.", a.ConfigName, rev)
		say("  Go back at any time with: gennix rollback (or pick the previous entry in the boot menu)")
		if pv.RebootKernel {
			say("  The kernel changed: reboot to start the new kernel (everything else is already active).")
		}
		if a.ConfigName != "system" {
			store.MarkDeployed(a.ConfigName, rev)
		}
	})
}

// activate runs steps 5 and 6 for a built system: trial with watchdogs, then
// keep. done is called after a successful, permanent deploy.
func activate(sys string, pv deploy.Preview, dry, trialOnly bool, done func()) error {
	say := func(format string, v ...any) { fmt.Fprintf(os.Stderr, format+"\n", v...) }
	r := deploy.NewRunner(dry, os.Stderr)
	if dry {
		say("\n(dry run: these are the privileged steps that would run)")
	}
	if pv.BootOnly {
		say("\n[5/6] This change cannot be tried live; registering it for the next boot…")
		if err := r.Boot(sys); err != nil {
			return err
		}
		if !dry {
			say("\n✓ Reboot to start it. The previous system stays in the boot menu.")
		}
		return nil
	}

	say("\n[5/6] Trial: activating the new system with an automatic way back (%d s after it is active)…", deploy.TrialSeconds)
	confirm := deploy.AskKeep(deploy.Input, os.Stderr)
	if dry {
		confirm = func(time.Time) bool { return true }
	}
	if err := r.Trial(sys, confirm); err != nil {
		return err
	}
	if trialOnly {
		if err := r.Keep(sys, "none"); err != nil {
			return err
		}
		if !dry {
			say("\n✓ Active until the next reboot (then the boot default starts again). Make it permanent with: gennix apply")
		}
		return nil
	}

	say("\n[6/6] Keeping it: adding it to the boot menu…")
	if err := r.Keep(sys, "switch"); err != nil {
		return err
	}
	if dry {
		say("\n(dry run) Every check passed; the steps above are what would run. Nothing was changed.")
		return nil
	}
	done()
	return nil
}

// sinceRunning describes what this deploy changes compared with what runs now,
// in versions of the configuration.
func sinceRunning(a *app.App, rev string) string {
	name, ver := deploy.RunningConfig()
	var b strings.Builder
	switch {
	case name == "":
		b.WriteString("Running now: a system that was not deployed by gennix.\n")
	case name != a.ConfigName:
		fmt.Fprintf(&b, "Running now: configuration %q (version %s). This replaces it with %q.\n", name, ver, a.ConfigName)
	case ver == rev:
		fmt.Fprintf(&b, "Running now: this configuration, version %s (the latest).\n", ver)
	default:
		vs, _ := workspace.History(a.Dir(), 50)
		var newer []string
		for _, v := range vs {
			if v.ID == ver {
				break
			}
			newer = append(newer, fmt.Sprintf("  %s  %s", v.ID, v.Message))
		}
		fmt.Fprintf(&b, "Running now: this configuration, version %s. New since then:\n%s\n", ver, strings.Join(newer, "\n"))
		b.WriteString("(see a version's changes with: gennix show <version>)\n")
	}
	return b.String()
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
	fmt.Fprint(os.Stderr, indent(pv.String()))
	return activate(g.Path, pv, *dry, *trialOnly, func() {
		fmt.Fprintf(os.Stderr, "\n✓ Back on generation %d; it is the default at boot.\n", g.Number)
		if pv.RebootKernel {
			fmt.Fprintln(os.Stderr, "  Its kernel differs: reboot to start it.")
		}
	})
}

// makeDefault repairs a running system that is not the boot default (after a
// power cut during a deploy, or a deploy outside gennix): no switch needed.
func makeDefault(sys string, dry bool) error {
	if deploy.IsDefault(sys) {
		return nil
	}
	fmt.Fprintln(os.Stderr, "It is not the default in the boot menu, though; making it the default…")
	if err := deploy.NewRunner(dry, os.Stderr).Boot(sys); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "✓ It is now the default at boot.")
	return nil
}

func indent(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		b.WriteString("      " + l + "\n")
	}
	return b.String()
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
		return makeDefault(sys, false)
	}
	return activate(sys, pv, false, *trialOnly, func() {})
}
