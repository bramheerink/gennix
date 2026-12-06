# Chaos test of gennix's deploy safety net: a VM with a real EFI boot loader is
# thrown wildly different systems, slow and hanging activations, crashes,
# power cuts, concurrent deploys and a full /boot. After every round the
# machine must be on a known-good system, with no gennix leftovers, and the
# admin user must still have sudo.
#
# Run: nix-build tests/chaos.nix   (about 20 minutes)
{ pkgs ? import <nixpkgs> { } }:
let
  gennix = import ../default.nix { inherit pkgs; };
in
pkgs.testers.runNixOSTest {
  name = "gennix-chaos";

  nodes.machine =
    { pkgs, lib, ... }:
    {
      virtualisation.useBootLoader = true;
      virtualisation.useEFIBoot = true;
      virtualisation.memorySize = 2048;
      boot.loader.systemd-boot.enable = true;
      boot.loader.efi.canTouchEfiVariables = true;

      environment.systemPackages = [ gennix ];
      users.users.alice = {
        isNormalUser = true;
        extraGroups = [ "wheel" ];
      };
      security.sudo.wheelNeedsPassword = false;

      # the systems gennix gets thrown at it
      specialisation = {
        trial.configuration.environment.etc."gennix-marker".text = "trial";
        trial2.configuration.environment.etc."gennix-marker".text = "trial2";
        broken.configuration = {
          environment.etc."gennix-marker".text = "broken";
          systemd.services.gennix-fails = {
            wantedBy = [ "multi-user.target" ];
            serviceConfig.Type = "oneshot";
            serviceConfig.ExecStart = "${pkgs.coreutils}/bin/false";
          };
        };
        badact.configuration = {
          environment.etc."gennix-marker".text = "badact";
          system.activationScripts.gennixBad = "false";
        };
        slow.configuration = {
          environment.etc."gennix-marker".text = "slow";
          system.activationScripts.gennixSlow = "sleep 40";
        };
        hang.configuration = {
          environment.etc."gennix-marker".text = "hang";
          system.activationScripts.gennixHang = "sleep infinity";
        };
        nowheel.configuration = {
          environment.etc."gennix-marker".text = "nowheel";
          users.users.alice.extraGroups = lib.mkForce [ ];
        };
        pwsudo.configuration = {
          environment.etc."gennix-marker".text = "pwsudo";
          security.sudo.wheelNeedsPassword = lib.mkForce true;
        };
        kernel.configuration = {
          environment.etc."gennix-marker".text = "kernel";
          boot.kernelPackages = pkgs.linuxPackages_latest;
        };
        iface.configuration = {
          environment.etc."gennix-marker".text = "iface";
          system.systemBuilderCommands = "echo -n 999 > $out/init-interface-version";
        };
      };
    };

  testScript = ''
    import re, time

    machine.wait_for_unit("multi-user.target")
    machine.succeed("nix-env -p /nix/var/nix/profiles/system --set $(readlink -f /run/current-system)")

    def cur():
        return machine.succeed("readlink -f /run/current-system").strip()

    def prof():
        return machine.succeed("readlink -f /nix/var/nix/profiles/system").strip()

    base = cur()
    sp = {n: machine.succeed(f"readlink -f {base}/specialisation/{n}").strip()
          for n in ["trial", "trial2", "broken", "badact", "slow", "hang", "nowheel", "pwsudo", "kernel", "iface"]}

    def g(args, stdin="", env="GENNIX_TRIAL_SECONDS=20"):
        """run gennix as alice; returns (rc, output)"""
        feed = f"printf '{stdin}' | " if stdin else "true | "
        rc, out = machine.execute(f"{feed}setsid -w runuser -u alice -- env {env} gennix {args} 2>&1")
        print(out)
        return rc, out

    def bg(args, env, log, stdin="sleep 9999"):
        machine.succeed(f"({stdin}) | setsid runuser -u alice -- env {env} gennix {args} >{log} 2>&1 &")

    def active_units():
        out = machine.succeed("systemctl list-units --all --plain --no-legend --state=active,activating 'gennix-*' || true")
        return [l.split()[0] for l in out.splitlines() if l.strip()]

    def clean(expect, timeout=300):
        """the end state of every round: on `expect`, no gennix leftovers, alice still admin"""
        # first the trial must be over (a slow activation or a pending watchdog
        # may still be busy), then nothing may linger
        machine.wait_until_succeeds("test ! -e /run/gennix-trial", timeout=timeout)
        machine.wait_until_succeeds(f"test $(readlink -f /run/current-system) = {expect}", timeout=timeout)
        machine.wait_until_succeeds("! systemctl list-units --all --plain --no-legend --state=active,activating 'gennix-*' | grep -q .", timeout=15)  # nothing may linger
        # a revert gennix runs itself is not a unit: wait for it to release the trial
        machine.wait_until_succeeds("test ! -e /run/gennix-trial", timeout=300)
        machine.succeed("test ! -e /nix/var/nix/gcroots/gennix-prev")
        machine.wait_until_succeeds(f"test $(readlink -f /run/current-system) = {expect}", timeout=60)
        machine.succeed("runuser -u alice -- sudo -n true")
        machine.succeed("systemctl is-system-running | grep -Eq 'running|degraded'")

    def marker():
        return machine.succeed("cat /etc/gennix-marker 2>/dev/null || echo none").strip()

    def back_to_base():
        rc, _ = g(f"activate {base}", stdin="keep\\n")
        assert rc == 0
        clean(base)
        assert prof() == base

    with subtest("1. declining switches back"):
        rc, out = g(f"activate {sp['trial']}", stdin="no\\n")
        assert rc != 0 and "not kept" in out, out
        clean(base)
        assert prof() == base

    with subtest("2. a broken activation script is reverted at once"):
        t = time.time()
        rc, out = g(f"activate {sp['badact']}")
        assert rc != 0 and "previous system is active again" in out, out
        assert time.time() - t < 60
        clean(base)

    with subtest("3. a failing service is reverted"):
        rc, out = g(f"activate {sp['broken']}")
        assert rc != 0 and "activation failed" in out, out
        clean(base)
        machine.fail("systemctl cat gennix-fails.service")

    with subtest("4. a slow activation: the trial window starts after it"):
        rc, out = g(f"activate {sp['slow']}", stdin="", env="GENNIX_TRIAL_SECONDS=20")
        # no answer: it must still have offered (close to) the full window
        m = re.search(r"within (\d+) seconds", out)
        assert m and int(m.group(1)) >= 9, out
        clean(base)
        machine.succeed("mkfifo /tmp/f4")
        bg(f"activate {sp['slow']}", "GENNIX_TRIAL_SECONDS=30", "/tmp/s4.log", stdin="cat /tmp/f4")
        machine.wait_until_succeeds("grep -q 'within' /tmp/s4.log", timeout=120)
        machine.succeed("echo keep > /tmp/f4")
        machine.wait_until_succeeds("! pgrep -x gennix", timeout=120)
        print(machine.succeed("cat /tmp/s4.log"))
        assert cur() == sp["slow"] and prof() == sp["slow"]
        back_to_base()

    with subtest("5. gennix killed during a slow activation (within budget): watchdog 2 switches back"):
        bg(f"activate {sp['slow']}", "GENNIX_TRIAL_SECONDS=15 GENNIX_ACTIVATION_SECONDS=60", "/tmp/s5.log")
        machine.wait_until_succeeds("systemctl is-active 'gennix-activate-*'", timeout=60)
        machine.succeed("pkill -KILL -x gennix")
        clean(base, timeout=300)
        assert prof() == base
        print(machine.succeed("journalctl -u 'gennix-revert-*' --no-pager | tail -20"))

    with subtest("5b. gennix AND its root step killed: watchdog 1 must switch back on its own"):
        t0 = machine.succeed("date +%s").strip()
        bg(f"activate {sp['slow']}", "GENNIX_TRIAL_SECONDS=15 GENNIX_ACTIVATION_SECONDS=60", "/tmp/s5b.log")
        machine.wait_until_succeeds("systemctl is-active 'gennix-activate-*'", timeout=60)
        machine.succeed("pkill -KILL -x gennix; pkill -KILL -f 'gennix[-]trial' || true")
        clean(base, timeout=400)
        out = machine.succeed(f"journalctl --since @{t0} --no-pager")
        assert re.search(r"gennix-revert-\w+-1\.service", out) and "switched back" in out, "watchdog 1 did not do it"

    with subtest("6. a hanging activation is stopped and reverted (gennix killed)"):
        bg(f"activate {sp['hang']}", "GENNIX_TRIAL_SECONDS=15 GENNIX_ACTIVATION_SECONDS=25", "/tmp/s6.log")
        machine.wait_until_succeeds("systemctl is-active 'gennix-activate-*'", timeout=60)
        machine.succeed("pkill -KILL -x gennix")
        clean(base, timeout=300)
        machine.fail("pgrep -f 'sleep infinity'")

    with subtest("7. a hanging activation with gennix alive"):
        rc, out = g(f"activate {sp['hang']}", env="GENNIX_TRIAL_SECONDS=15 GENNIX_ACTIVATION_SECONDS=25")
        assert rc != 0, out
        clean(base, timeout=300)

    with subtest("8. gennix exits right after activating: watchdog 2 switches back"):
        rc, out = g(f"activate {sp['trial']}", env="GENNIX_TRIAL_SECONDS=15 GENNIX_TEST=1 GENNIX_FAULT=after-activate")
        assert rc == 99, out
        assert marker() == "trial"
        clean(base, timeout=120)

    with subtest("9. apply --test, then another trial declined: back to the TEST system"):
        rc, out = g(f"activate -test {sp['trial']}", stdin="keep\\n")
        assert rc == 0, out
        clean(sp["trial"])
        assert prof() == base
        machine.succeed("mkfifo /tmp/f9")
        bg(f"activate {sp['trial2']}", "GENNIX_TRIAL_SECONDS=60", "/tmp/s9.log", stdin="cat /tmp/f9")
        machine.wait_until_succeeds("grep -q within /tmp/s9.log", timeout=120)
        machine.succeed("nix-collect-garbage >/dev/null 2>&1")  # prev (trial) is in no profile
        machine.succeed(f"test -e {sp['trial']}/bin/switch-to-configuration")
        machine.succeed("echo no > /tmp/f9")
        clean(sp["trial"])
        assert marker() == "trial" and prof() == base
        # a reboot ends a --test deploy
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        clean(base)

    with subtest("10. two deploys at once: exactly one runs"):
        machine.succeed("mkfifo /tmp/fa")
        bg(f"activate {sp['trial']}", "GENNIX_TRIAL_SECONDS=60", "/tmp/a.log", stdin="cat /tmp/fa")
        machine.wait_until_succeeds("grep -q within /tmp/a.log", timeout=120)
        rc, out = g(f"activate {sp['trial2']}", stdin="keep\\n")
        assert rc != 0 and "another deploy" in out, out
        assert marker() == "trial"
        machine.succeed("echo no > /tmp/fa")
        clean(base)
        # started in the same instant: exactly one may ever activate
        t0 = machine.succeed("date +%s").strip()
        bg(f"activate {sp['trial']}", "GENNIX_TRIAL_SECONDS=15", "/tmp/r1.log")
        bg(f"activate {sp['trial2']}", "GENNIX_TRIAL_SECONDS=15", "/tmp/r2.log")
        machine.wait_until_succeeds("! pgrep -x gennix", timeout=240)
        logs = machine.succeed("cat /tmp/r1.log; echo ====; cat /tmp/r2.log")
        print(logs)
        assert logs.count("gennix: another deploy") == 1, logs
        units = set(re.findall(r"gennix-activate-\w+", machine.succeed(f"journalctl --since @{t0} --no-pager")))
        assert len(units) == 1, f"two activations ran at once: {units}"
        clean(base)

    with subtest("11. the machine crashes during a trial"):
        bg(f"activate {sp['trial']}", "GENNIX_TRIAL_SECONDS=60", "/tmp/s11.log")
        machine.wait_until_succeeds("grep -q within /tmp/s11.log", timeout=120)
        machine.crash()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        clean(base)
        rc, out = g(f"activate {sp['trial']}", stdin="keep\\n")
        assert rc == 0, out
        clean(sp["trial"])
        back_to_base()

    with subtest("12. losing admin rights: keep cannot run, so it switches back"):
        for n in ["nowheel", "pwsudo"]:
            rc, out = g(f"activate {sp[n]}", stdin="keep\\n", env="GENNIX_TRIAL_SECONDS=20")
            # nowheel: gennix's own check refuses; pwsudo: sudo itself refuses first
            assert rc != 0 and ("not keeping it" in out or "sudo refused" in out), out
            clean(base, timeout=120)
            assert prof() == base

    with subtest("13. power cut between registering and switching"):
        bg(f"activate {sp['trial']}", "GENNIX_TRIAL_SECONDS=30 GENNIX_TEST=1 GENNIX_FAULT=after-set", "/tmp/s13.log", stdin="echo keep; sleep 9999")
        machine.wait_until_succeeds("grep -q 'hanging after registering' /tmp/s13.log", timeout=120)
        machine.crash()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        # the boot loader was not updated yet, so the old system booted
        assert cur() == base, cur()
        print(machine.succeed("runuser -u alice -- gennix rollback --dry </dev/null 2>&1 || true"))
        back_to_base()

    with subtest("14. a different kernel"):
        k0 = machine.succeed("uname -r").strip()
        rc, out = g(f"activate {sp['kernel']}", stdin="keep\\n")
        assert rc == 0 and "kernel or initrd changes" in out, out
        assert machine.succeed("uname -r").strip() == k0
        clean(sp["kernel"])
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        assert machine.succeed("uname -r").strip() != k0
        clean(sp["kernel"])
        back_to_base()
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        assert machine.succeed("uname -r").strip() == k0

    with subtest("15. /boot is full: the boot default stays the old system"):
        loader = machine.succeed("cat /boot/loader/loader.conf")
        machine.succeed("dd if=/dev/zero of=/boot/fill bs=1M 2>/dev/null || true")
        rc, out = g(f"activate {sp['kernel']}", stdin="keep\\n")
        assert rc != 0 and "boot menu could not be updated" in out, out
        assert prof() == base, prof()
        assert machine.succeed("cat /boot/loader/loader.conf") == loader
        machine.succeed("rm /boot/fill")
        # NixOS's systemd-boot installer leaves this behind when /boot is full;
        # the next deploy must cope with it (gennix removes it)
        machine.succeed("test -e /boot/loader/loader.tmp && echo 'leftover loader.tmp present' || true")
        machine.wait_until_succeeds("! systemctl list-units --all --plain --no-legend --state=active,activating 'gennix-*' | grep -q .")
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        clean(base)

    with subtest("16. rollback to an older generation"):
        for n in ["trial", "trial2"]:
            rc, out = g(f"activate {sp[n]}", stdin="keep\\n")
            assert rc == 0, out
        clean(sp["trial2"])
        gens = machine.succeed("ls -l /nix/var/nix/profiles/ | grep -o 'system-[0-9]*-link -> .*'")
        target = [l for l in gens.splitlines() if l.endswith(sp["trial"])][0]
        mnum = re.search(r"system-(\d+)-link", target)
        assert mnum
        num = mnum.group(1)
        rc, out = g(f"rollback {num}", stdin="yes\\nno\\n")
        assert rc != 0, out
        clean(sp["trial2"])
        rc, out = g(f"rollback {num}", stdin="yes\\nkeep\\n")
        assert rc == 0, out
        machine.succeed("test ! -e /boot/loader/loader.tmp")
        clean(sp["trial"])
        assert prof() == sp["trial"]
        rc, out = g("rollback 999", stdin="yes\\nkeep\\n")
        assert rc != 0 and "no generation 999" in out, out
        back_to_base()

    with subtest("17. a change that cannot be switched live goes to the next boot"):
        rc, out = g(f"activate {sp['iface']}")
        assert rc == 0, out
        assert cur() == base and prof() == sp["iface"]
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        assert cur() == sp["iface"]
  '';
}
