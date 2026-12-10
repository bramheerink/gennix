package flow

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"gennix/internal/app"
	"gennix/internal/configs"
	"gennix/internal/deploy"
	"gennix/internal/release"
	"gennix/internal/workspace"
)

// UpgradeOptions of gennix update / gennix upgrade.
type UpgradeOptions struct {
	Major    bool // to the next release (upgrade); otherwise the newest of this one (update)
	Check    bool // only report what would change; nothing is saved or deployed
	Dry      bool // run every check and show the privileged commands, change nothing
	Advanced bool // allow risky changes after showing them
	Yes      bool // do not ask before saving (the trial still asks before keeping)
}

// Upgrade moves the configuration of a to newer NixOS code, then builds,
// tries and keeps it like a deploy. It is one change on its own: the
// configuration must be what runs now. The new version is saved before the
// build (so the system records it), and undone again unless the new system
// is kept; root's channel follows only a kept system.
//
//	running? → prepare + check (report) → yes? → save → build → guards → trial → keep → channel
func Upgrade(ctx context.Context, a *app.App, store *configs.Store, o UpgradeOptions, ui UI) error {
	system := "your system"
	if a.Remote != "" {
		system = a.Remote.Host()
	}
	fail := func(format string, v ...any) error {
		return fmt.Errorf(format+"\nNothing on "+system+" was changed.", v...)
	}
	if a.ConfigName == "system" {
		return fail("the running system's own configuration (/etc/nixos) is never changed by gennix; make your own copy with: gennix new <name>")
	}
	unlock := a.HoldEdits() // no other change until this is done (the trial is short)
	defer unlock()
	if err := workspace.Clean(a.Dir()); err != nil {
		return fail("%v", err)
	}
	// on another machine: read it, and start from the NixOS release it runs
	if err := ui.onMachine(ctx, a, store); err != nil {
		return fail("%v", err)
	}
	rev := workspace.Head(a.Dir())
	if name, ver := deploy.ParseRevision(ui.Machine.Revision); !o.Check && (name != a.ConfigName || ver != rev) {
		return fail("An upgrade must be the only change to what runs, but %s does not run version %s of %q yet.\n"+
			"Deploy it first with: gennix apply (or see what an upgrade would change with: --check)", ui.where(), rev, a.ConfigName)
	}

	what := "update"
	if o.Major {
		what = "upgrade"
	}
	ui.say("Preparing the %s of %q: downloading the new NixOS code and checking your configuration with it…", what, a.ConfigName)
	u, err := a.PrepareUpgrade(ctx, o.Major)
	var up app.ErrUpToDate
	if errors.As(err, &up) {
		ui.say("%s", up.Msg)
		// the configuration is current, but the channel there was left
		// behind (its last step did not finish): finish it
		if built := release.Find(a.RemoteNixpkgs); ui.remote() && !o.Check && !o.Dry && built != "" &&
			a.Target(ctx).Kind == "channel" && ui.Machine.ChannelRelease != built {
			channel := "nixos-" + release.Version(built)
			if strings.Contains(built, "pre") {
				channel = "nixos-unstable"
			}
			pointChannel(ctx, a, ui, channel, built)
		}
		return nil
	}
	if err != nil {
		return fail("%v", err)
	}
	saved := false
	defer func() {
		if !saved {
			u.Undo()
		}
	}()
	if ui.remote() && ui.Machine.StoreFree >= 0 && uint64(ui.Machine.StoreFree) < app.MinFreeStore/2 {
		u.Problems = append(u.Problems, fmt.Sprintf("only %.1f GB free in /nix/store on %s; the new system needs room there too. Free space there with: ssh %s nix-collect-garbage --delete-older-than 14d",
			float64(ui.Machine.StoreFree)/(1<<30), ui.where(), ui.Machine.Remote))
	}
	ui.say("\n%s", u)
	if len(u.Problems) > 0 {
		return fail("Fix the problems above first; your files were put back as they were.")
	}
	if o.Check {
		ui.say("(check only: your files were put back as they were)")
		return nil
	}
	if !o.Yes && !o.Dry {
		if ui.Ask == nil || !ui.Ask(fmt.Sprintf("Save this and build NixOS %s?", short(u))) {
			return fail("Not confirmed; your files were put back as they were.")
		}
	}

	// saved first: the system then records the version it was built from
	newRev := "upgrade"
	if !o.Dry {
		if err := workspace.Commit(a.Dir(), u.Message()); err != nil {
			return fail("%v", err)
		}
		saved = true
		newRev = workspace.Head(a.Dir())
	}
	kept := false
	defer func() {
		if saved && !kept {
			if _, err := workspace.Restore(a.Dir(), rev, mainRel(a)); err != nil {
				ui.say("! could not put the configuration back to version %s: %v (do it with: gennix restore %s)", rev, err, rev)
			} else {
				ui.say("The configuration is back at version %s (the %s is in its history: gennix history).", rev, what)
			}
		}
	}()
	n := u.New

	ui.say("\n[2/6] Building the complete system with the new NixOS code (no root needed; this downloads a lot)…")
	var buildLog bytes.Buffer
	sys, err := workspace.Build(ctx, n.Target(ctx), deploy.RevisionFor(a.ConfigName, newRev), &buildLog)
	if err != nil {
		fmt.Fprint(ui.Out, n.Diagnose(ctx, buildLog.String()))
		return fail("Building the system failed.")
	}
	ui.say("      ✓ %s", sys)

	ui.say("\n[3/6] Safety checks against %s (lockout, disks, boot loader)…", ui.where())
	facts, err := deploy.ReadFacts(ctx, n.Target(ctx))
	if err != nil {
		return fail("%v", err)
	}
	findings, err := ui.checkMachine(ctx, facts, sys)
	if err != nil {
		return fail("%v", err)
	}
	if deploy.Blocked(findings, o.Advanced) {
		return fail("Deploying this would risk locking you out or an unbootable machine.")
	}

	ui.say("\n[4/6] Comparing with what runs on %s…", ui.where())
	pv := deploy.PreviewOn(ui.Machine, sys)
	fmt.Fprint(ui.Out, Indent(pv.String()))
	if pv.BootOnly {
		return fail("This %s can only take effect at a reboot, which gennix does not do as a trial. Deploy it with: gennix apply after saving it yourself.", what)
	}
	if pv.AlreadyRunning {
		// kept before, but the last step (the channel) did not finish:
		// finish it now
		if o.Dry {
			return nil
		}
		ui.say("This system already runs on %s (an earlier %s was kept); finishing the last step…", ui.where(), what)
		if err := MakeDefault(sys, false, ui); err != nil {
			return err
		}
	} else {
		if ui.remote() {
			if err := CopyTo(ctx, ui.Machine.Remote, sys, o.Dry, ui); err != nil {
				return fail("%v", err)
			}
		}
		err = Activate(sys, pv, o.Dry, false, ui, func() {})
		if o.Dry {
			return err
		}
	}
	// what boots decides: a kept system (even with a failed service) keeps
	// the configuration it was built from
	if ui.remote() {
		s, serr := deploy.RemoteStatus(ctx, ui.Machine.Remote)
		kept = serr == nil && s.Default == sys
		if serr != nil {
			ui.say("! could not read what %s boots now (%v); treating the %s as not kept", ui.where(), serr, what)
		}
	} else {
		kept = deploy.IsDefault(sys)
	}
	if !kept {
		if err == nil {
			err = fmt.Errorf("the new system was not kept")
		}
		return err
	}
	store.MarkDeployed(a.ConfigName, newRev)
	on := ""
	if ui.remote() {
		on = " on " + ui.where()
	}
	ui.say("\n✓ NixOS %s is running%s and is the default at boot (configuration %q, version %s).", short(u), on, a.ConfigName, newRev)
	ui.say("  Go back at any time with: gennix rollback (or pick the previous entry in the boot menu)")
	if pv.RebootKernel {
		ui.say("  The kernel changed: reboot to start the new kernel.")
	}
	if u.Kind == "channel" && ui.remote() && u.Nixpkgs != "" {
		// from now on, apply builds with the new release (also when the
		// channel there cannot follow: gennix never quietly moves back)
		if err := a.UseRemoteNixpkgs(ctx, store, u.Nixpkgs); err != nil {
			ui.say("! %v", err)
		}
	}
	if u.Kind == "channel" {
		pointChannel(ctx, a, ui, u.Channel, u.To)
	}
	return err
}

// pointChannel makes root's nixos channel on the machine deployed to follow
// channel and download release to, so the configuration and the channel agree.
func pointChannel(ctx context.Context, a *app.App, ui UI, channel, to string) {
	on := ""
	if ui.remote() {
		on = " on " + ui.where()
	}
	ui.say("\nLast step: pointing root's nixos channel%s at %s, so the configuration and the channel agree…", on, channel)
	if cerr := ui.runner(false).SetChannel(app.ChannelURLBase + "/" + channel); cerr != nil {
		ui.say("! %v", cerr)
	} else if now := channelNow(ctx, a, ui); now != "" && now != to {
		if release.Newer(now, to) {
			ui.say("  The channel moved on to %s in the meantime; get that too with: gennix update", now)
		} else {
			how := "sudo nix-channel --update nixos"
			if ui.remote() {
				how = "ssh " + string(ui.Machine.Remote) + " nix-channel --update nixos"
			}
			ui.say("! root's channel%s still has %s, not %s; download it with: %s", on, now, to, how)
		}
	} else {
		ui.say("  ✓ channel %s", channel)
	}
}

func short(u *app.Upgrade) string {
	if v := release.Version(u.To); v != "" && u.Major {
		return v
	}
	if r := release.Find(u.To); r != "" {
		return r[len("nixos-"):]
	}
	return u.ToVer
}

func mainRel(a *app.App) string {
	rel, err := filepath.Rel(a.Dir(), a.SystemConfig)
	if err != nil {
		return "configuration.nix"
	}
	return rel
}

// channelNow is the release root's nixos channel has now, on the machine
// deployed to.
func channelNow(ctx context.Context, a *app.App, ui UI) string {
	if !ui.remote() {
		return a.LocalRelease(ctx)
	}
	m, err := deploy.RemoteMachine(ctx, ui.Machine.Remote, nil)
	if err != nil {
		return ""
	}
	return m.ChannelRelease
}
