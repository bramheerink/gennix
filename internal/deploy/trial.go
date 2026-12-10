package deploy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gennix/internal/remote"
)

// The deploy safety net, all of it run as root by small scripts (one sudo
// call per phase, so an expiring sudo timestamp never strands a half-done
// step):
//
//  1. trial: take the host-wide trial lock, pin the running system (prev) with
//     a GC root, arm watchdog 1, activate the new system as its own systemd
//     unit with a time limit (independent of gennix and of your terminal),
//     then arm watchdog 2 for your trial window and retire watchdog 1.
//  2. keep: retire watchdog 2, register the new system as the boot default
//     and switch to it; if the boot loader cannot be updated, put the old
//     default back so profile and boot menu always agree.
//  3. revert (yourself, or a watchdog after a timeout): stop a hanging
//     activation, wait until no other activation holds the lock, and switch
//     back to prev, the system that was actually running before (not the
//     profile, which differs after `apply --test`).
//
// A watchdog's timer is a root systemd unit: if gennix crashes, the terminal
// closes or the activation hangs, the machine still switches back by itself.

const systemProfile = "/nix/var/nix/profiles/system"

// ActivationBudget is how long an activation may take before it is stopped
// and reverted (GENNIX_ACTIVATION_SECONDS overrides it, for tests).
var ActivationBudget = envSeconds("GENNIX_ACTIVATION_SECONDS", 20, 600)

// TrialSeconds is how long the user has to confirm a trial activation
// (GENNIX_TRIAL_SECONDS overrides it, for tests).
var TrialSeconds = envSeconds("GENNIX_TRIAL_SECONDS", 15, 120)

func envSeconds(name string, min, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n >= min {
		return n
	}
	return def
}

// fault makes gennix stop hard at a named point, for the end-to-end tests
// (only with GENNIX_TEST=1).
func fault(point string) {
	if os.Getenv("GENNIX_TEST") == "1" && os.Getenv("GENNIX_FAULT") == point {
		fmt.Fprintf(os.Stderr, "GENNIX_FAULT: stopping at %s\n", point)
		os.Exit(99)
	}
}

func faultArg() string {
	if os.Getenv("GENNIX_TEST") == "1" {
		return os.Getenv("GENNIX_FAULT")
	}
	return ""
}

// common is shared by the scripts. Every tool comes from prev, the system that
// was running before: it is known to work and stays in place during a trial.
const common = `
set -u
# Ctrl-C or a closing terminal must not cut a step in half: finish it (the
# watchdogs still guard the trial)
trap '' INT HUP
id=$1 prev=$2 revert=$3; shift 3
export PATH="$prev/sw/bin" LC_ALL=C
lockdir=/run/gennix-trial
gcroot=/nix/var/nix/gcroots/gennix-prev
# held by a trial or keep script for as long as it runs (not by the revert,
# which a running trial may wait for): a lock directory without a holder and
# without gennix units is left over from a crash
holdlock() { exec 9>/run/gennix-trial.lock && flock -w 60 9; }
finish() { # end this trial: its own watchdogs always, the lock only if it is ours
  if [ -n "$id" ]; then # one by one: a unit that is already gone fails the whole command
    for t in 1 2; do systemctl stop "gennix-revert-$id-$t.timer" 2>/dev/null; done
  fi
  if [ "$(cat $lockdir/id 2>/dev/null)" = "$id" ]; then
    rm -f $gcroot; rm -rf $lockdir
  fi
  echo "gennix: trial $id finished" >&2
}
`

// revertScript switches back to prev. Run by the watchdogs and by gennix.
const revertScript = common + `
systemctl stop "gennix-activate-$id.service" 2>/dev/null   # a hanging activation
rc=1; n=0
while [ $n -lt 10 ]; do
  # wait until no activation holds switch-to-configuration's lock; the lock is
  # only used to wait (switch-to-configuration takes it itself)
  flock -w 600 /run/nixos/switch-to-configuration.lock true
  "$prev/bin/switch-to-configuration" test; rc=$?
  [ $rc -ne 1 ] && break
  n=$((n+1)); sleep 3
done
if [ $rc -eq 0 ] || [ $rc -eq 4 ]; then
  echo "gennix: switched back to $prev"
else
  echo "gennix: switching back to $prev FAILED (exit $rc); reboot and pick the previous entry in the boot menu" >&2
fi
finish
[ $rc -eq 0 ] || [ $rc -eq 4 ]
`

// trialScript: lock, pin, watchdog 1, activation, watchdog 2.
// Exit codes: 0 active on trial; 4 active on trial, but some services failed
// to start; 11 another deploy is busy; 12 could not arm
// a watchdog (nothing changed); 13 activation took too long and was reverted;
// otherwise the activation's exit code (already reverted).
const trialScript = common + `
new=$1 budget=$2 trial=$3 faultp=$4
busy() { systemctl list-units --all --plain --no-legend --state=active,activating 'gennix-revert-*' 'gennix-activate-*' | grep -q .; }
holdlock || { echo "another deploy is busy right now" >&2; exit 11; }
if ! mkdir $lockdir 2>/dev/null; then
  # we hold the script lock, so no trial or keep step is running: only active
  # gennix units mean another trial is waiting for its confirmation
  if busy; then
    echo "another deploy is in its trial right now" >&2; exit 11
  fi
  rm -rf $lockdir; mkdir $lockdir || exit 11
fi
echo "$id" > $lockdir/id
systemctl reset-failed 'gennix-revert-*' 'gennix-activate-*' 2>/dev/null
rm -f $gcroot   # from an older gennix
# keep prev alive during the trial; the root lives in /run, so a crash or
# reboot cannot leave it behind
nix-store --add-root $lockdir/prev --indirect --realise "$prev" >/dev/null || { finish; exit 12; }
watchdog() { # $1: number, $2: seconds
  systemd-run --quiet --collect --unit="gennix-revert-$id-$1" --on-active="$2" --timer-property=AccuracySec=1s \
    "$prev/sw/bin/bash" -c "$revert" gennix-revert "$id" "$prev" "$revert"
}
if ! watchdog 1 $((budget + trial)); then finish; exit 12; fi
systemd-run --quiet --collect --pipe --wait --service-type=exec --unit="gennix-activate-$id" \
  -p RuntimeMaxSec="$budget" "$new/bin/switch-to-configuration" test </dev/null
rc=$?
st=$(systemctl show -P ActiveState "gennix-revert-$id-1.service" 2>/dev/null)
if [ "$st" = active ] || [ "$st" = activating ] || [ ! -e $lockdir ]; then
  # watchdog 1 already fired (the activation took too long): let it finish
  while [ "$(systemctl show -P ActiveState "gennix-revert-$id-1.service")" = active ]; do sleep 1; done
  exit 13
fi
if [ $rc -ne 0 ] && [ $rc -ne 4 ]; then
  echo "activation failed (exit $rc); switching back" >&2
  systemctl stop "gennix-revert-$id-1.timer"
  bash -c "$revert" gennix-revert "$id" "$prev" "$revert"
  exit $((100 + rc))  # 100+: switch-to-configuration's own codes, apart from ours
fi
# the user's window starts now; arm watchdog 2 before retiring watchdog 1
if ! watchdog 2 "$trial"; then
  systemctl stop "gennix-revert-$id-1.timer"; bash -c "$revert" gennix-revert "$id" "$prev" "$revert"; exit 12
fi
systemctl stop "gennix-revert-$id-1.timer"
# 4: active, but some services failed to start: the person decides (no
# answer: watchdog 2 switches back)
if [ $rc -eq 4 ]; then
  echo "gennix: failed services:" >&2
  systemctl --failed --plain --no-legend 2>/dev/null | sed "s/^/  /" >&2
  exit 4
fi
exit 0
`

// keepScript retires watchdog 2 and (unless mode is "none") registers new
// as the boot default. Exit codes: 0 done; 13 watchdog 2 already switched
// back; 20 could not register; 21 boot loader failed, old default restored;
// otherwise switch-to-configuration's exit code.
const keepScript = common + `
new=$1 mode=$2 faultp=$3
holdlock || { echo "another deploy is busy right now" >&2; exit 11; }
if [ -z "$id" ] && [ -e $lockdir ] && systemctl list-units --all --plain --no-legend --state=active,activating "gennix-revert-*" | grep -q .; then
  echo "another deploy is in its trial right now" >&2; exit 11
fi
if [ -n "$id" ]; then
  # stop watchdog 2 first: after this it cannot start any more, so the checks
  # below cannot race it
  systemctl stop "gennix-revert-$id-2.timer" 2>/dev/null
  st=$(systemctl show -P ActiveState "gennix-revert-$id-2.service" 2>/dev/null)
  if [ "$st" = active ] || [ "$st" = activating ] || [ "$(cat $lockdir/id 2>/dev/null)" != "$id" ]; then
    while [ "$(systemctl show -P ActiveState "gennix-revert-$id-2.service")" = active ]; do sleep 1; done
    exit 13
  fi
  # last line of defence: after logging in again, can you still use sudo on
  # the new system? (your current session keeps its old groups, so test it
  # the way a new login would see it)
  u=${SUDO_USER:-}
  if [ -n "$u" ] && [ "$u" != root ]; then
    l=$(/run/wrappers/bin/sudo -n -l -U "$u" 2>&1)
    why=""
    # only an explicit "not allowed" counts (other sudo implementations word
    # their listing differently)
    case "$l" in *"is not allowed to run sudo"*|*"not in the sudoers"*) why="$u could no longer use sudo";; esac
    [ -x /run/wrappers/bin/sudo ] || why="sudo is gone"
    # a local account (in /etc/shadow) whose password is locked or empty; users
    # from LDAP/SSSD have no line here and are not judged
    nopw=no
    if line=$(getent -s files shadow "$u"); then
      case "$(printf %s "$line" | cut -d: -f2)" in ""|"!"*|"*"*) nopw=yes;; esac
    fi
    if [ -z "$why" ] && [ $nopw = yes ] && ! printf %s "$l" | grep -q NOPASSWD; then
      why="sudo would ask $u for a password, and $u has none"
    fi
    if [ -n "$why" ]; then
      echo "gennix: not keeping it: $why after logging in again" >&2
      bash -c "$revert" gennix-revert "$id" "$prev" "$revert"
      exit 14
    fi
  fi
fi
if [ "$mode" = none ]; then finish; exit 0; fi
# a boot loader installation that crashed (e.g. on a full /boot) leaves
# loader.tmp behind, and systemd-boot then refuses every later install; we
# hold the deploy lock, so no other installation is running
for t in /boot/loader/loader.tmp /boot/efi/loader/loader.tmp /efi/loader/loader.tmp; do
  if [ -e "$t" ]; then rm -f "$t"; echo "gennix: removed $t, left behind by an earlier boot loader installation that failed" >&2; fi
done
old=$(readlink -f /nix/var/nix/profiles/system)
nix-env -p /nix/var/nix/profiles/system --set "$new" || { finish; exit 20; }
newgen=$(readlink /nix/var/nix/profiles/system | sed -n "s/^system-\([0-9]*\)-link$/\1/p")
[ "$faultp" = after-set ] && { sync; echo "GENNIX_FAULT: hanging after registering" >&2; sleep 100000; }
"$new/bin/switch-to-configuration" "$mode"; rc=$?
if [ $rc -eq 1 ]; then
  # the boot loader could not be updated: keep profile and boot menu in agreement
  nix-env -p /nix/var/nix/profiles/system --rollback
  [ -n "$newgen" ] && nix-env -p /nix/var/nix/profiles/system --delete-generations "$newgen"
  "$old/bin/switch-to-configuration" boot
  finish; exit 21
fi
finish
[ $rc -eq 0 ] && exit 0
exit $((100 + rc))
`

// Runner executes the privileged steps. Dry only describes them.
type Runner struct {
	// NonInteractive: sudo never prompts (sudo -n); the TUI validated it first
	NonInteractive bool
	Dry            bool
	Out            io.Writer

	// Remote: the machine is another one, reached as root over SSH (every
	// step a fresh connection); "" for this machine (sudo)
	Remote remote.Target

	id   string // this trial
	prev string // the system that was running before it
}

// NewRunner prepares a deploy against the running system.
func NewRunner(dry bool, out io.Writer) *Runner {
	return &Runner{Dry: dry, Out: out, id: strconv.FormatInt(time.Now().UnixNano()/1e6, 36), prev: realpath("/run/current-system")}
}

// NewRemoteRunner prepares a deploy to another machine, whose running system
// is prev (read over SSH just before).
func NewRemoteRunner(t remote.Target, prev string, dry bool, out io.Writer) *Runner {
	return &Runner{Remote: t, Dry: dry, Out: out, id: strconv.FormatInt(time.Now().UnixNano()/1e6, 36), prev: prev}
}

// root runs a script as root with prev's bash; it returns the exit code.
func (r *Runner) root(what, script string, args ...string) (int, error) {
	if r.Dry {
		if r.Remote != "" {
			fmt.Fprintf(r.Out, "  $ ssh %s bash -c <%s> %s\n", r.Remote, what, strings.Join(args, " "))
		} else {
			fmt.Fprintf(r.Out, "  $ sudo bash -c <%s> %s\n", what, strings.Join(args, " "))
		}
		return 0, nil
	}
	if r.prev == "" {
		return -1, fmt.Errorf("cannot find the running system (/run/current-system)")
	}
	full := append([]string{"--", filepath.Join(r.prev, "sw", "bin", "bash"), "-c", script, "gennix-" + what, r.id, r.prev, revertScript}, args...)
	// Ctrl-C in the terminal reaches every process in it; the root step
	// finishes regardless, so gennix waits for it and says so
	signal.Ignore(os.Interrupt, syscall.SIGHUP)
	defer signal.Reset(os.Interrupt, syscall.SIGHUP)
	if r.Remote != "" {
		// its own process group: Ctrl-C in the terminal must not cut the
		// connection while the step runs there
		cmd := r.Remote.Command(context.Background(), full[1:]...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Stdout, cmd.Stderr = r.Out, r.Out
		err := cmd.Run()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode(), nil
		}
		return 0, err
	}
	if r.NonInteractive {
		full = append([]string{"-n"}, full...)
	}
	cmd := exec.Command("sudo", full...)
	cmd.Stdout, cmd.Stderr = r.Out, r.Out
	if !r.NonInteractive {
		cmd.Stdin = os.Stdin
	}
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	return 0, err
}

// switchError explains switch-to-configuration's exit codes in plain language.
func switchError(code int) string {
	switch code {
	case 1:
		return "a pre-switch check failed (or another activation was running)"
	case 2:
		return "the activation script failed"
	case 4:
		return "some services failed to start (see above)"
	case 100:
		return "this change can only take effect after a reboot"
	}
	return fmt.Sprintf("switch-to-configuration exited with code %d", code)
}

// Trial activates newSystem until the next reboot, guarded by root watchdogs
// that switch back to the previously running system unless confirm returns
// true in time. confirm is called once the new system is active, with the
// deadline of the user's window. Nothing is added to the boot menu here; on
// success call Keep.
func (r *Runner) Trial(newSystem string, confirm func(deadline time.Time) bool) error {
	if !r.Dry && r.Remote == "" {
		v := []string{"-v"}
		if r.NonInteractive {
			v = []string{"-n", "-v"}
		}
		if err := exec.Command("sudo", v...).Run(); err != nil {
			return fmt.Errorf("sudo is needed to deploy: %w", err)
		}
	}
	code, err := r.root("trial", trialScript, newSystem, strconv.Itoa(ActivationBudget), strconv.Itoa(TrialSeconds), faultArg())
	if err != nil {
		return err
	}
	switch code {
	case 0:
	case 4:
		fmt.Fprintln(r.Out, "\n⚠ The new system is active, but some services failed to start (listed above).\n  A service can fail on its first start for a good reason (it waits for a\n  setting or a login); if you need them now, do not keep it.")
	case 255:
		if r.Remote != "" {
			return fmt.Errorf("the connection to %s broke during the trial (see above). If the new system was already active, the watchdog there switches back to the previous one by itself within %d s; nothing was kept", r.Remote.Host(), ActivationBudget+TrialSeconds)
		}
		return fmt.Errorf("the trial could not start (exit 255). Nothing was changed")
	case 11:
		return fmt.Errorf("another deploy is in its trial right now; it switches back by itself if nobody keeps it. Try again in a few minutes")
	case 12:
		return fmt.Errorf("could not arm the safety watchdog, so nothing was changed")
	case 13:
		return fmt.Errorf("activating took longer than %d s, so it was stopped and your previous system is active again", ActivationBudget)
	default:
		if code < 100 {
			return fmt.Errorf("the trial could not start (exit %d; did sudo refuse?). Nothing was changed", code)
		}
		return fmt.Errorf("activation failed: %s. Your previous system is active again", switchError(code-100))
	}
	deadline := time.Now().Add(time.Duration(TrialSeconds) * time.Second)
	fault("after-activate")
	if !confirm(deadline) {
		fmt.Fprintln(r.Out, "Switching back to the previous system…")
		if c, err := r.root("revert", revertScript); err != nil || c != 0 {
			return fmt.Errorf("switching back failed; the watchdog retries, or reboot and pick the previous entry in the boot menu")
		}
		return fmt.Errorf("not kept: your previous system is active again")
	}
	return nil
}

// Keep ends a successful trial. mode "switch" also makes newSystem the boot
// default, "none" keeps it only until the next reboot (apply --test).
func (r *Runner) Keep(newSystem, mode string) error {
	code, err := r.root("keep", keepScript, newSystem, mode, faultArg())
	if err != nil {
		return err
	}
	if code == 255 && r.Remote != "" {
		return fmt.Errorf("could not reach %s again with a new connection, so it was not kept: the new system may have cut off SSH or the network. The watchdog there switches back to the previous system by itself within %d s", r.Remote.Host(), TrialSeconds)
	}
	return keepError(code)
}

// Boot registers newSystem for the next boot only (it cannot be switched to
// live). No trial: the running system does not change.
func (r *Runner) Boot(newSystem string) error {
	r.id = ""
	code, err := r.root("keep", keepScript, newSystem, "boot", faultArg())
	if err != nil {
		return err
	}
	if code == 255 && r.Remote != "" {
		return fmt.Errorf("the connection to %s broke (see above); check with gennix status whether the new system was registered for the next boot", r.Remote.Host())
	}
	return keepError(code)
}

// channelScript points root's nixos channel (the <nixpkgs> of every channel
// configuration, /etc/nixos included) at url and downloads it.
const channelScript = common + `
url=$1
export HOME=/root
# download now: Nix reuses what it fetched from the same URL within the hour
export NIX_CONFIG="tarball-ttl = 0"
nix-channel --add "$url" nixos && nix-channel --update nixos
`

// SetChannel makes root's nixos channel follow url (after an upgrade was
// kept, so the channel matches the running system).
func (r *Runner) SetChannel(url string) error {
	code, err := r.root("channel", channelScript, url)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("setting the channel failed (exit %d); do it yourself with:\n  sudo nix-channel --add %s nixos && sudo nix-channel --update nixos", code, url)
	}
	return nil
}

func keepError(code int) error {
	switch code {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("could not keep it: sudo asked for your password again (its time ran out, or the new system changed sudo), and it cannot ask here. Nothing was added to the boot menu; the watchdog switches back to your previous system by itself within the trial time. Deploy again")
	case 14:
		return fmt.Errorf("not kept: with the new system you could no longer use sudo after logging in again (see above), so your previous system is active again. Fix the users or sudo settings")
	case 11:
		return fmt.Errorf("another deploy is in its trial right now; nothing was changed. Try again in a few minutes")
	case 13:
		return fmt.Errorf("too late: the trial time was up and your previous system is active again. Deploy again to retry")
	case 20:
		return fmt.Errorf("could not register the new system in the boot menu; it stays active until the next reboot, then your previous system starts")
	case 21:
		return fmt.Errorf("the boot menu could not be updated (often because /boot is full), so the previous system stays the boot default; the new one stays active until the next reboot. Free space with nix-collect-garbage -d and deploy again")
	case 104:
		return fmt.Errorf("the new system is the boot default, but some services failed to start (see above); go back with: gennix rollback")
	}
	if code > 100 {
		return fmt.Errorf("the new system is the boot default, but switching to it reported: %s; go back with: gennix rollback", switchError(code-100))
	}
	return fmt.Errorf("could not keep it: sudo refused (exit %d). Did the new system change your sudo rights, or does sudo now want a password you do not have? "+
		"Nothing was added to the boot menu, and the watchdog switches back to your previous system by itself within the trial time", code)
}

// Input is the terminal, shared by every question so that no answer typed
// ahead is lost to a reader that buffered it.
var Input = bufio.NewReader(os.Stdin)

// Ask reads one answer line, lower-cased.
func Ask(in *bufio.Reader) string {
	line, _ := in.ReadString('\n')
	return strings.TrimSpace(strings.ToLower(line))
}

// IsDefault reports whether system is what the boot menu starts by default.
func IsDefault(system string) bool { return sameFile(system, systemProfile) }
