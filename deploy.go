package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"nixtui/internal/app"
	"nixtui/internal/configs"
	"nixtui/internal/deploy"
	"nixtui/internal/nixos"
	"nixtui/internal/workspace"
)

// runDeploy is the deploy state machine. Nothing on the system changes unless
// every step passes, and what gets activated is exactly the system that was
// built and checked (its store path; nothing is re-evaluated as root).
//
//	check → build → (boot test) → guards → preview → trial (watchdog) → keep → commit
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
	rev := workspace.Head(a.Dir())
	var buildLog bytes.Buffer
	sys, err := workspace.Build(ctx, a.Target(ctx), rev, &buildLog)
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
	findings := deploy.Guards(facts, deploy.CurrentStateVersion(nixos.ConfigPath()))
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
		if a.ConfigName != "system" && !*dry {
			store.MarkDeployed(a.ConfigName, rev)
		}
		return nil
	}

	r := deploy.Runner{Dry: *dry, Out: os.Stderr}
	if *dry {
		say("\n(dry run: these are the privileged steps that would run)")
	}

	if pv.BootOnly {
		say("\n[5/6] This change cannot be tried live; registering it for the next boot…")
		if err := r.Commit(sys, "boot"); err != nil {
			return err
		}
		say("\n✓ Reboot to start configuration %q. The previous system stays in the boot menu.", a.ConfigName)
		return markDeployed(a, store, rev, *dry)
	}

	say("\n[5/6] Trial: activating the new system with an automatic way back (%d s)…", deploy.TrialSeconds)
	confirm := deploy.AskKeep(os.Stdin, os.Stderr)
	if *dry {
		confirm = func(time.Time) bool { return true }
	}
	if err := r.Trial(sys, confirm); err != nil {
		return err
	}
	if *trialOnly {
		say("\n✓ Configuration %q is active until the next reboot. Make it permanent with: nixtui apply", a.ConfigName)
		return nil
	}

	say("\n[6/6] Keeping it: adding it to the boot menu…")
	if err := r.Commit(sys, "switch"); err != nil {
		return err
	}
	if *dry {
		say("\n(dry run) Every check passed; the steps above are what would run. Nothing was changed.")
		return nil
	}
	say("\n✓ Configuration %q (version %s) is now running and is the default at boot.", a.ConfigName, rev)
	say("  Go back at any time with: nixtui rollback (or pick the previous entry in the boot menu)")
	if pv.RebootKernel {
		say("  The kernel changed: reboot to start the new kernel (everything else is already active).")
	}
	return markDeployed(a, store, rev, *dry)
}

func markDeployed(a *app.App, store *configs.Store, rev string, dry bool) error {
	if dry || a.ConfigName == "system" {
		return nil
	}
	return store.MarkDeployed(a.ConfigName, rev)
}

func indent(s string) string {
	out := ""
	for _, l := range splitLines(s) {
		out += "      " + l + "\n"
	}
	return out
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// tail returns the last n lines of a build log, for when something fails.
func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n") + "\n"
}

// runActivate activates an already built system (a store path) with the same
// trial / watchdog / commit steps as apply. It exists for the end-to-end
// deploy test, which boots a VM and activates prebuilt systems in it.
func runActivate(args []string) error {
	fs := flag.NewFlagSet("activate", flag.ContinueOnError)
	trialOnly := fs.Bool("test", false, "keep the new system only until the next reboot")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: nixtui activate [-test] <system store path>")
	}
	sys := fs.Arg(0)
	pv := deploy.MakePreview(sys)
	fmt.Fprint(os.Stderr, pv.String())
	if pv.AlreadyRunning {
		return nil
	}
	r := deploy.Runner{Out: os.Stderr}
	if pv.BootOnly {
		return r.Commit(sys, "boot")
	}
	if err := r.Trial(sys, deploy.AskKeep(os.Stdin, os.Stderr)); err != nil {
		return err
	}
	if *trialOnly {
		return nil
	}
	return r.Commit(sys, "switch")
}
