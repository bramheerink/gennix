package workspace

import (
	"context"
	"fmt"
	"gennix/internal/nixos"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// bootTestExpr boots the configuration headless with the NixOS test framework
// and records what happened. The VM is built from the configuration itself, so
// it boots straight into it, kernel included.
const bootTestExpr = `{ configFile }:
let pkgs = import <nixpkgs> { }; in
pkgs.testers.runNixOSTest {
  name = "gennix-boottest";
  node.pkgsReadOnly = false; # configurations may set nixpkgs.config (e.g. allowUnfree)
  nodes.machine = { lib, ... }: {
    imports = [ (/. + configFile) ];
    virtualisation.memorySize = lib.mkDefault 4096;
    virtualisation.cores = lib.mkDefault 4;
  };
  testScript = ''
    import os
    report = []
    start_all()
    machine.wait_for_unit("multi-user.target", timeout=900)
    report.append("booted=1")
    # wait until boot has really finished, so late failures are seen too
    state = machine.execute("timeout 300 systemctl is-system-running --wait")[1].strip()
    report.append("state=" + state)
    users = machine.succeed("getent passwd | awk -F: '$3>=1000 && $3<60000 && $7 !~ /nologin|false/ {print $1}'").split()
    logins = [u + ":" + ("ok" if machine.execute("su -l " + u + " -c true")[0] == 0 else "failed") for u in users]
    report.append("logins=" + ",".join(logins))
    failed = machine.succeed("systemctl list-units --state=failed --no-legend --plain | awk '{print $1}'").split()
    report.append("failed=" + ",".join(failed))
    if machine.execute("systemctl cat display-manager.service")[0] == 0:
        machine.wait_for_unit("display-manager.service", timeout=300)
        machine.sleep(15)
        machine.screenshot("screen")
        report.append("graphical=1")
    with open(os.path.join(os.environ["out"], "gennix-report.txt"), "w") as f:
        f.write("\n".join(report) + "\n")
  '';
}`

type BootReport struct {
	Booted      bool
	State       string   // systemctl is-system-running after boot finished: running or degraded
	Logins      []string // user:ok or user:failed
	FailedUnits []string
	Graphical   bool
	Screenshot  string // path to a PNG of the login screen, if graphical
	ResultDir   string
}

// BootTest builds the configuration, boots it in a headless VM and checks that
// it reaches multi-user.target. progress receives Nix's output.
func BootTest(ctx context.Context, t nixos.Target, progress io.Writer) (*BootReport, error) {
	if err := t.Allowed(); err != nil {
		return nil, err
	}
	if t.Kind == "flake" {
		return nil, fmt.Errorf("the boot test does not support flake configurations yet; try it with gennix vm")
	}
	configPath := t.Config
	dir := filepath.Join(VMDir(), "..", "boottest")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	link := filepath.Join(dir, "result")
	args := []string{"-E", bootTestExpr, "--argstr", "configFile", configPath, "-o", link}
	args = append(args, t.BuildArgs()...)
	cmd := exec.CommandContext(ctx, "nix-build", args...)
	cmd.Stdout, cmd.Stderr = io.Discard, progress
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("the boot test failed (the system did not come up, or did not build): %w", err)
	}
	res, err := filepath.EvalSymlinks(link)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(res, "gennix-report.txt"))
	if err != nil {
		return nil, fmt.Errorf("boot test finished without a report: %w", err)
	}
	r := &BootReport{ResultDir: res}
	for _, l := range strings.Split(string(data), "\n") {
		k, v, _ := strings.Cut(l, "=")
		switch k {
		case "booted":
			r.Booted = v == "1"
		case "failed":
			if v != "" {
				r.FailedUnits = strings.Split(v, ",")
			}
		case "graphical":
			r.Graphical = v == "1"
		case "state":
			r.State = v
		case "logins":
			if v != "" {
				r.Logins = strings.Split(v, ",")
			}
		}
	}
	if png := filepath.Join(res, "screen.png"); r.Graphical {
		if _, err := os.Stat(png); err == nil {
			r.Screenshot = png
		}
	}
	return r, nil
}

func (r *BootReport) String() string {
	var b strings.Builder
	if r.Booted {
		fmt.Fprintf(&b, "✓ boots in a VM (system state: %s)\n", r.State)
	}
	real, vm := ClassifyUnits(r.FailedUnits)
	switch {
	case len(real) == 0 && len(vm) == 0:
		b.WriteString("✓ no failed services\n")
	case len(real) == 0:
		fmt.Fprintf(&b, "✓ no real failures (%s failed only because a VM lacks the hardware)\n", strings.Join(vm, ", "))
	default:
		fmt.Fprintf(&b, "✗ failed services: %s\n", strings.Join(real, ", "))
		if len(vm) > 0 {
			fmt.Fprintf(&b, "  (also %s, which need real hardware)\n", strings.Join(vm, ", "))
		}
	}
	for _, l := range r.Logins {
		u, s, _ := strings.Cut(l, ":")
		if s == "ok" {
			fmt.Fprintf(&b, "✓ account %s exists with a working shell\n", u)
		} else {
			fmt.Fprintf(&b, "✗ account %s has no working shell\n", u)
		}
	}
	if r.Graphical {
		b.WriteString("✓ the login screen came up")
		if r.Screenshot != "" {
			b.WriteString(": " + r.Screenshot)
		}
		b.WriteString("\n")
	}
	b.WriteString("  Note: the test VM has its own virtual disks, boot loader and hardware: this shows that the\n" +
		"  system and its services come up, not that your disks, encryption, boot loader, GPU or Wi-Fi\n" +
		"  work, and not that your password is right. The trial deploy (gennix apply) adds a live check\n" +
		"  with an automatic way back, but disks, encryption and the boot loader are only really\n" +
		"  tested by the next reboot; the previous system stays in the boot menu for that.\n")
	return b.String()
}

// OK reports whether the boot test found real problems.
func (r *BootReport) OK() bool {
	real, _ := ClassifyUnits(r.FailedUnits)
	for _, l := range r.Logins {
		if strings.HasSuffix(l, ":failed") {
			return false
		}
	}
	return r.Booted && len(real) == 0
}

// vmExpected are services that commonly fail in a VM only because it lacks
// the real hardware.
var vmExpected = []string{"fwupd", "fwupd-refresh", "tlp", "thermald", "throttled", "bluetooth", "ModemManager",
	"tpm2-", "systemd-pstore", "pstore", "NetworkManager-wait-online", "systemd-backlight", "power-profiles-daemon",
	"thinkfan", "fprintd", "upower", "iio-sensor-proxy", "systemd-rfkill", "nvidia", "auto-cpufreq"}

// ClassifyUnits splits failed units into real failures and VM-only ones.
func ClassifyUnits(units []string) (real, vm []string) {
	for _, u := range units {
		name := strings.TrimSuffix(strings.TrimSuffix(u, ".service"), ".socket")
		expected := false
		for _, p := range vmExpected {
			if strings.HasPrefix(name, p) {
				expected = true
				break
			}
		}
		if expected {
			vm = append(vm, u)
		} else {
			real = append(real, u)
		}
	}
	return real, vm
}

// NeedsReboot reports whether the running system uses a different kernel than
// the one it was booted with (e.g. after a deploy that changed the kernel).
func NeedsReboot() bool {
	booted, err1 := filepath.EvalSymlinks("/run/booted-system/kernel")
	current, err2 := filepath.EvalSymlinks("/run/current-system/kernel")
	return err1 == nil && err2 == nil && booted != current
}
