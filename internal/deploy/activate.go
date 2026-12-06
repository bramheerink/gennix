package deploy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	systemProfile = "/nix/var/nix/profiles/system"
	watchdogUnit  = "gennix-revert"
)

// TrialSeconds is how long the user has to confirm a trial activation
// (GENNIX_TRIAL_SECONDS overrides it, for tests).
var TrialSeconds = func() int {
	if n, err := strconv.Atoi(os.Getenv("GENNIX_TRIAL_SECONDS")); err == nil && n >= 15 {
		return n
	}
	return 120
}()

// Preview describes what deploying newSystem would change, without root.
type Preview struct {
	AlreadyRunning bool
	RebootKernel   bool // this deploy changes the kernel or initrd
	RebootPending  bool // an earlier deploy already changed them; the machine was not rebooted since
	BootOnly       bool // init interface or switch inhibitors changed: only "deploy for next boot" is possible
	BootOnlyWhy    string
	Added          []string // systemd units
	Removed        []string
	Changed        []string
}

func realpath(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return r
}

func sameFile(a, b string) bool {
	ra, rb := realpath(a), realpath(b)
	return ra != "" && ra == rb
}

func readTrim(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

// MakePreview compares newSystem with the running and the booted system.
func MakePreview(newSystem string) Preview {
	var p Preview
	cur := "/run/current-system"
	p.AlreadyRunning = sameFile(newSystem, cur)
	if p.AlreadyRunning {
		return p
	}
	changed := func(a, b, f string) bool { return !sameFile(filepath.Join(a, f), filepath.Join(b, f)) }
	p.RebootKernel = changed(newSystem, cur, "kernel") || changed(newSystem, cur, "initrd")
	p.RebootPending = changed(cur, "/run/booted-system", "kernel") || changed(cur, "/run/booted-system", "initrd")

	if a, b := readTrim(filepath.Join(newSystem, "init-interface-version")), readTrim(filepath.Join(cur, "init-interface-version")); a != b {
		p.BootOnly, p.BootOnlyWhy = true, "the init system interface changed"
	}
	if a, b := readTrim(filepath.Join(newSystem, "switch-inhibitors")), readTrim(filepath.Join(cur, "switch-inhibitors")); a != "" && b != "" && a != b {
		p.BootOnly, p.BootOnlyWhy = true, "a component that cannot be switched live changed ("+a+")"
	}

	units := func(sys string) map[string]string {
		out := map[string]string{}
		dir := filepath.Join(sys, "etc", "systemd", "system")
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".wants") || strings.HasSuffix(e.Name(), ".requires") || strings.HasSuffix(e.Name(), ".d") {
				continue
			}
			out[e.Name()] = realpath(filepath.Join(dir, e.Name()))
		}
		return out
	}
	oldU, newU := units(cur), units(newSystem)
	for n, t := range newU {
		switch o, ok := oldU[n]; {
		case !ok:
			p.Added = append(p.Added, n)
		case o != t:
			p.Changed = append(p.Changed, n)
		}
	}
	for n := range oldU {
		if _, ok := newU[n]; !ok {
			p.Removed = append(p.Removed, n)
		}
	}
	sort.Strings(p.Added)
	sort.Strings(p.Removed)
	sort.Strings(p.Changed)
	return p
}

func (p Preview) String() string {
	if p.AlreadyRunning {
		return "This exact system is already running; nothing to deploy.\n"
	}
	var b strings.Builder
	list := func(what string, names []string) {
		if len(names) == 0 {
			return
		}
		shown := names
		if len(shown) > 8 {
			shown = shown[:8]
		}
		more := ""
		if len(names) > len(shown) {
			more = fmt.Sprintf(" (+%d more)", len(names)-len(shown))
		}
		fmt.Fprintf(&b, "  %-9s %d: %s%s\n", what, len(names), strings.Join(shown, ", "), more)
	}
	b.WriteString("What changes:\n")
	list("added", p.Added)
	list("removed", p.Removed)
	list("changed", p.Changed)
	if len(p.Added)+len(p.Removed)+len(p.Changed) == 0 {
		b.WriteString("  no services change\n")
	}
	if p.RebootKernel {
		b.WriteString("  the kernel or initrd changes: a reboot is needed for that part\n")
	}
	if p.RebootPending {
		b.WriteString("  note: an earlier deploy changed the kernel or initrd and this machine has not been rebooted since\n")
	}
	if p.BootOnly {
		fmt.Fprintf(&b, "  cannot be activated live (%s): it will be deployed for the next boot\n", p.BootOnlyWhy)
	}
	return b.String()
}

// Runner executes privileged commands. Dry only prints them.
type Runner struct {
	Dry bool
	Out io.Writer
}

func (r Runner) sudo(args ...string) (int, error) {
	fmt.Fprintf(r.Out, "  $ sudo %s\n", strings.Join(args, " "))
	if r.Dry {
		return 0, nil
	}
	cmd := exec.Command("sudo", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, r.Out, r.Out
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), err
	}
	return 0, err
}

// switchError explains switch-to-configuration's exit codes in plain language.
func switchError(code int) string {
	switch code {
	case 1:
		return "a pre-switch check or the boot loader installation failed (or another deploy was running)"
	case 2:
		return "the activation script failed"
	case 4:
		return "some services failed to start (see above)"
	case 100:
		return "this change can only take effect after a reboot"
	}
	return fmt.Sprintf("switch-to-configuration exited with code %d", code)
}

func (r Runner) stopWatchdog() {
	if r.Dry {
		fmt.Fprintf(r.Out, "  $ sudo systemctl stop %s.timer\n", watchdogUnit)
		return
	}
	exec.Command("sudo", "systemctl", "stop", watchdogUnit+".timer", watchdogUnit+".service").Run()
	exec.Command("sudo", "systemctl", "reset-failed", watchdogUnit+".timer", watchdogUnit+".service").Run()
}

func (r Runner) revertNow() {
	fmt.Fprintln(r.Out, "Reverting to the previous system…")
	r.sudo(filepath.Join(systemProfile, "bin", "switch-to-configuration"), "test")
	r.stopWatchdog()
}

// Trial activates newSystem until the next reboot, guarded by a root watchdog
// that switches back to the current generation after TrialSeconds unless the
// user confirms. confirm is called once the new system is active; it must
// return true to keep it. Nothing is added to the boot menu here.
func (r Runner) Trial(newSystem string, confirm func(deadline time.Time) bool) error {
	if _, err := r.sudo("-v"); err != nil {
		return fmt.Errorf("sudo is needed to deploy: %w", err)
	}
	r.stopWatchdog() // leftovers from an interrupted run
	// The watchdog runs as a root timer, independent of gennix and of your
	// session: if anything hangs or crashes, the old system comes back.
	if _, err := r.sudo("systemd-run", "--unit="+watchdogUnit, fmt.Sprintf("--on-active=%d", TrialSeconds),
		"--timer-property=AccuracySec=1s", filepath.Join(systemProfile, "bin", "switch-to-configuration"), "test"); err != nil {
		return fmt.Errorf("could not arm the safety watchdog, so nothing was changed: %w", err)
	}
	deadline := time.Now().Add(time.Duration(TrialSeconds) * time.Second)
	code, err := r.sudo(filepath.Join(newSystem, "bin", "switch-to-configuration"), "test")
	if err != nil {
		r.revertNow()
		return fmt.Errorf("activation failed: %s. Your previous system is active again", switchError(code))
	}
	if !confirm(deadline) {
		r.revertNow()
		return fmt.Errorf("not confirmed: your previous system is active again")
	}
	r.stopWatchdog()
	return nil
}

// Commit makes newSystem the default generation (boot menu) and activates it.
// mode is "switch" (activate now and on boot) or "boot" (only on next boot).
func (r Runner) Commit(newSystem, mode string) error {
	if _, err := r.sudo("nix-env", "-p", systemProfile, "--set", newSystem); err != nil {
		return fmt.Errorf("could not register the new generation: %w", err)
	}
	code, err := r.sudo(filepath.Join(newSystem, "bin", "switch-to-configuration"), mode)
	if err != nil {
		if code == 1 {
			return fmt.Errorf("the boot menu could not be updated (often because /boot is full). The new system is registered; free space with nix-collect-garbage -d and deploy again")
		}
		return fmt.Errorf("%s; your previous system is still in the boot menu (gennix rollback)", switchError(code))
	}
	return nil
}

// AskKeep asks on the terminal whether to keep the trial, with a countdown.
func AskKeep(in io.Reader, out io.Writer) func(time.Time) bool {
	return func(deadline time.Time) bool {
		left := time.Until(deadline) - 10*time.Second // stay ahead of the watchdog
		fmt.Fprintf(out, "\nThe new system is active on trial. Check that everything works.\n"+
			"Type \"keep\" and Enter within %d seconds to keep it; anything else, or no answer, switches back.\n> ", int(left.Seconds()))
		answer := make(chan string, 1)
		go func() {
			line, _ := bufio.NewReader(in).ReadString('\n')
			answer <- strings.TrimSpace(strings.ToLower(line))
		}()
		select {
		case a := <-answer:
			return a == "keep"
		case <-time.After(left):
			fmt.Fprintln(out, "\nNo answer.")
			return false
		}
	}
}

// Generation is one entry of the system profile.
type Generation struct {
	Generation            int    `json:"generation"`
	Date                  string `json:"date"`
	NixOSVersion          string `json:"nixosVersion"`
	KernelVersion         string `json:"kernelVersion"`
	ConfigurationRevision string `json:"configurationRevision"`
	Current               bool   `json:"current"`
}

// Generations lists the system generations (no root needed).
func Generations() ([]Generation, error) {
	out, err := exec.Command("nixos-rebuild", "list-generations", "--json").Output()
	if err != nil {
		return nil, fmt.Errorf("listing generations failed: %w", err)
	}
	var gens []Generation
	return gens, json.Unmarshal(out, &gens)
}

// Rollback switches back to the previous generation after confirmation.
func Rollback(in io.Reader, out io.Writer) error {
	gens, err := Generations()
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "System generations (newest first):")
	for i, g := range gens {
		if i == 6 {
			break
		}
		mark := "  "
		if g.Current {
			mark = "▸ "
		}
		rev := g.ConfigurationRevision
		if rev == "" || rev == "Unknown" {
			rev = "-"
		}
		fmt.Fprintf(out, "%s%3d  %s  kernel %-8s  gennix version %s\n", mark, g.Generation, g.Date, g.KernelVersion, rev)
	}
	if len(gens) < 2 {
		return fmt.Errorf("there is no previous generation to go back to")
	}
	fmt.Fprintf(out, "\nSwitch back to the generation before the current one? Type \"yes\": ")
	line, _ := bufio.NewReader(in).ReadString('\n')
	if strings.TrimSpace(strings.ToLower(line)) != "yes" {
		return fmt.Errorf("not confirmed; nothing changed")
	}
	cmd := exec.Command("sudo", "nixos-rebuild", "switch", "--rollback")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, out
	return cmd.Run()
}
