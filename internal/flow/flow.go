// Package flow is the deploy state machine, shared by the command line and
// the TUI. Nothing on the system changes unless every step passes, and what
// gets activated is exactly the system that was built and checked (its store
// path; nothing is re-evaluated as root).
//
//	saved? → check → build → (boot test) → guards → preview → trial (watchdogs) → keep
package flow

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"gennix/internal/app"
	"gennix/internal/configs"
	"gennix/internal/deploy"
	"gennix/internal/remote"
	"gennix/internal/workspace"
)

// Options of a deploy.
type Options struct {
	TrialOnly bool // keep the new system only until the next reboot
	BootTest  bool // also boot it in a headless VM first
	Advanced  bool // allow risky changes after showing them
	Dry       bool // run every check and show the privileged commands, change nothing
}

// UI is how the flow talks to the person deploying.
type UI struct {
	Out io.Writer // progress, in plain text lines
	// Confirm asks whether to keep the new system, before deadline.
	Confirm func(deadline time.Time) bool
	// Ask asks a yes/no question before something is saved (nil: no).
	Ask func(question string) bool
	// Sudo is called right before the first step that needs root; the TUI
	// asks for the password there. nil: sudo asks in the terminal itself.
	Sudo func() error
	// NonInteractive: sudo must never prompt (the TUI owns the terminal).
	NonInteractive bool
	// Machine: deploy to another machine (root over SSH); nil for this one
	Machine *deploy.Machine
}

func (ui UI) say(format string, v ...any) { fmt.Fprintf(ui.Out, format+"\n", v...) }

func (ui UI) runner(dry bool) *deploy.Runner {
	if ui.Machine != nil && ui.Machine.Remote != "" {
		return deploy.NewRemoteRunner(ui.Machine.Remote, ui.Machine.Running, dry, ui.Out)
	}
	r := deploy.NewRunner(dry, ui.Out)
	r.NonInteractive = ui.NonInteractive
	return r
}

func (ui UI) remote() bool { return ui.Machine != nil && ui.Machine.Remote != "" }

// where names the machine deployed to.
func (ui UI) where() string {
	if ui.remote() {
		return ui.Machine.Remote.Host()
	}
	return "this machine"
}

func (ui UI) sudo(dry bool) error {
	if dry || ui.Sudo == nil || ui.remote() {
		return nil
	}
	return ui.Sudo()
}

// Deploy checks, builds and activates the configuration of a.
func Deploy(ctx context.Context, a *app.App, store *configs.Store, o Options, ui UI) error {
	system := "your system"
	if a.Remote != "" {
		system = a.Remote.Host()
	}
	fail := func(format string, v ...any) error {
		return fmt.Errorf(format+"\nNothing on "+system+" was changed.", v...)
	}
	if a.Remote != "" {
		ui.say("Deploying configuration %q to %s", a.ConfigName, a.Remote)
	} else {
		ui.say("Deploying configuration %q", a.ConfigName)
	}
	if err := ui.onMachine(ctx, a, store); err != nil {
		return fail("%v", err)
	}

	// What gets deployed must be a saved version: then the version recorded in
	// the system (and shown by gennix configs / rollback) is exactly what runs.
	// no edits from now until the build is done and checked: an agent or
	// another window changing a file in between would get built unchecked
	unlock := func() {}
	defer func() { unlock() }()
	rev := ""
	if a.ConfigName != "system" {
		unlock = a.HoldEdits()
		if err := workspace.Clean(a.Dir()); err != nil {
			return fail("%v", err)
		}
		rev = workspace.Head(a.Dir())
		ui.say("%s", Indent(sinceRunning(a, rev, ui.Machine.Revision)))
	}

	ui.say("\n[1/6] Checking the configuration (syntax, full evaluation, every value forced)…")
	report, ok, err := a.Verify(ctx)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprint(ui.Out, report)
		return fail("The configuration is not valid.")
	}
	ui.say("      ✓ valid")

	ui.say("\n[2/6] Building the complete system (no root needed)…")
	var buildLog bytes.Buffer
	sys, err := workspace.Build(ctx, a.Target(ctx), deploy.RevisionFor(a.ConfigName, rev), &buildLog)
	if err != nil {
		fmt.Fprint(ui.Out, a.Diagnose(ctx, buildLog.String()))
		return fail("Building the system failed.")
	}
	ui.say("      ✓ %s", sys)
	// the rebuild check knows this now: no evaluation needed after the deploy
	a.RememberBuilt(ctx, rev, sys)

	if o.BootTest {
		ui.say("\n[2b]  Booting it in a headless VM…")
		r, err := workspace.BootTest(ctx, a.Target(ctx), ui.Out)
		if err != nil {
			return fail("%v", err)
		}
		fmt.Fprint(ui.Out, r.String())
		if !r.OK() {
			return fail("The configuration did not come up cleanly in the VM.")
		}
	}

	ui.say("\n[3/6] Safety checks against %s (lockout, disks, boot loader)…", ui.where())
	facts, err := deploy.ReadFacts(ctx, a.Target(ctx))
	if err != nil {
		return fail("%v", err)
	}
	findings, err := ui.checkMachine(ctx, facts, sys)
	if err != nil {
		return fail("%v", err)
	}
	if deploy.Blocked(findings, o.Advanced) {
		hint := ""
		if !deploy.Blocked(findings, true) {
			hint = "\nIf you are sure about these risks, deploy with --advanced."
		}
		return fail("Deploying this would risk locking you out or an unbootable machine.%s", hint)
	}

	// what was checked and built must still be what is saved: a change in
	// between (another gennix, an agent) would be deployed under the wrong
	// version, or not be what was checked
	if a.ConfigName != "system" {
		if err := workspace.Clean(a.Dir()); err != nil || workspace.Head(a.Dir()) != rev {
			return fail("The configuration changed during the deploy (another gennix window or an agent?). Deploy again to check and build the new version.")
		}
	}
	unlock()
	unlock = func() {}

	ui.say("\n[4/6] Comparing with what runs on %s…", ui.where())
	pv := deploy.PreviewOn(ui.Machine, sys)
	fmt.Fprint(ui.Out, Indent(pv.String()))
	if pv.AlreadyRunning {
		if o.TrialOnly {
			return nil // --test never touches the boot menu
		}
		return MakeDefault(sys, o.Dry, ui)
	}
	if ui.remote() {
		if err := CopyTo(ctx, ui.Machine.Remote, sys, o.Dry, ui); err != nil {
			return fail("%v", err)
		}
	}
	return Activate(sys, pv, o.Dry, o.TrialOnly, ui, func() {
		where := ""
		if ui.remote() {
			where = " on " + ui.where()
		}
		ui.say("\n✓ Configuration %q (version %s) is now running%s and is the default at boot.", a.ConfigName, rev, where)
		if ui.remote() {
			ui.say("  Go back at any time with: gennix rollback (or pick the previous entry in its boot menu)")
		} else {
			ui.say("  Go back at any time with: gennix rollback (or pick the previous entry in the boot menu)")
		}
		if pv.RebootKernel {
			ui.say("  The kernel changed: reboot to start the new kernel (everything else is already active).")
		}
		if a.ConfigName != "system" {
			store.MarkDeployed(a.ConfigName, rev)
		}
	})
}

// Activate runs steps 5 and 6 for a built system: trial with watchdogs, then
// keep. done is called after a successful, permanent deploy.
func Activate(sys string, pv deploy.Preview, dry, trialOnly bool, ui UI, done func()) error {
	r := ui.runner(dry)
	if dry {
		ui.say("\n(dry run: these are the privileged steps that would run)")
	}
	if err := ui.sudo(dry); err != nil {
		return err
	}
	if pv.BootOnly {
		ui.say("\n[5/6] This change cannot be tried live; registering it for the next boot…")
		if err := r.Boot(sys); err != nil {
			return err
		}
		if !dry {
			ui.say("\n✓ Reboot to start it. The previous system stays in the boot menu.")
		}
		return nil
	}

	ui.say("\n[5/6] Trial: activating the new system with an automatic way back (%d s after it is active)…", deploy.TrialSeconds)
	confirm := ui.Confirm
	if dry {
		confirm = func(time.Time) bool { return true }
	}
	if err := r.Trial(sys, confirm); err != nil {
		return err
	}
	if trialOnly {
		if err := ui.sudo(dry); err != nil {
			return fmt.Errorf("not kept: %v. The watchdog switches back to your previous system by itself", err)
		}
		if err := r.Keep(sys, "none"); err != nil {
			return err
		}
		if !dry {
			ui.say("\n✓ Active until the next reboot (then the boot default starts again). Make it permanent with: gennix apply")
		}
		return nil
	}

	ui.say("\n[6/6] Keeping it: adding it to the boot menu…")
	if err := ui.sudo(dry); err != nil {
		return fmt.Errorf("not kept: %v. The watchdog switches back to your previous system by itself", err)
	}
	if err := r.Keep(sys, "switch"); err != nil {
		return err
	}
	if dry {
		ui.say("\n(dry run) Every check passed; the steps above are what would run. Nothing was changed.")
		return nil
	}
	done()
	return nil
}

// MakeDefault repairs a running system that is not the boot default (after a
// power cut during a deploy, or a deploy outside gennix): no switch needed.
func MakeDefault(sys string, dry bool, ui UI) error {
	if ui.remote() && ui.Machine.Default == sys || !ui.remote() && deploy.IsDefault(sys) {
		return nil
	}
	ui.say("It is not the default in the boot menu, though; making it the default…")
	if err := ui.sudo(dry); err != nil {
		return err
	}
	if err := ui.runner(dry).Boot(sys); err != nil {
		return err
	}
	ui.say("✓ It is now the default at boot.")
	return nil
}

// sinceRunning describes what this deploy changes compared with what runs now,
// in versions of the configuration.
func sinceRunning(a *app.App, rev, running string) string {
	name, ver := deploy.ParseRevision(running)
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

// Indent indents every line by six spaces (under a step heading).
func Indent(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		b.WriteString("      " + l + "\n")
	}
	return b.String()
}

// CopyTo sends a built system to another machine: only the store paths it
// lacks, and what a binary cache has is downloaded there instead of sent
// from here.
func CopyTo(ctx context.Context, t remote.Target, sys string, dry bool, ui UI) error {
	args := []string{"--to", string(t), "--use-substitutes", sys}
	if dry {
		ui.say("      $ nix-copy-closure %s", strings.Join(args, " "))
		return nil
	}
	ui.say("      Copying the system to %s (only what it does not have yet)…", t.Host())
	cmd := exec.CommandContext(ctx, "nix-copy-closure", args...)
	// the same connection settings as gennix's own: never ask, no shared connection
	cmd.Env = append(os.Environ(), "NIX_SSHOPTS="+strings.TrimSpace(os.Getenv("NIX_SSHOPTS")+" -o BatchMode=yes -o ControlMaster=no -o ControlPath=none -o ServerAliveInterval=5"))
	var errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = io.Discard, &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("copying the system to %s failed: %s", t.Host(), strings.TrimSpace(errb.String()))
	}
	ui.say("      ✓ copied")
	return nil
}

// checkMachine runs the safety checks of a built system against the machine
// it is deployed to (read again over SSH, now with the disks the
// configuration needs) and prints them.
func (ui *UI) checkMachine(ctx context.Context, facts *deploy.Facts, sys string) ([]deploy.Finding, error) {
	if ui.remote() {
		t := ui.Machine.Remote
		m, err := deploy.RemoteMachine(ctx, t, deploy.Devices(facts))
		if err != nil {
			return nil, err
		}
		ui.Machine = m
	}
	findings := deploy.Guards(facts, ui.Machine)
	if ui.remote() {
		t := ui.Machine.Remote
		findings = append(findings, deploy.AccessGuards(facts, ui.Machine, deploy.OfferedKeys(ctx, t), deploy.SSHPort(ctx, t))...)
	}
	if f := deploy.BootSpace(sys, ui.Machine); f != nil {
		findings = append(findings, *f)
	}
	for _, f := range findings {
		ui.say("      %s", f)
	}
	return findings, nil
}

// onMachine reads the machine a's configuration is deployed to into ui, and
// makes a channel configuration build with that machine's own NixOS release.
func (ui *UI) onMachine(ctx context.Context, a *app.App, store *configs.Store) error {
	if a.Remote == "" {
		ui.Machine = deploy.ThisMachine()
		return nil
	}
	m, err := deploy.RemoteMachine(ctx, a.Remote, nil)
	if err != nil {
		return err
	}
	ui.Machine = m
	note, err := a.MachineCode(ctx, store, m)
	if err != nil {
		return err
	}
	if note != "" {
		ui.say("%s", note)
	}
	return nil
}
