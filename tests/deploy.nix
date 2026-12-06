# End-to-end test of nixtui's deploy safety net, in a VM with a real EFI boot
# loader. It activates prebuilt systems (NixOS specialisations) through the
# same trial / watchdog / commit code that `nixtui apply` uses, and checks:
#   1. declining the trial switches back to the previous system;
#   2. if nixtui dies during the trial, the root watchdog switches back;
#   3. an activation in which a service fails is reverted;
#   4. "keep" commits the new system to the boot menu and it survives a reboot.
#
# Run: nix-build tests/deploy.nix
{ pkgs ? import <nixpkgs> { } }:
let
  nixtui = import ../default.nix { inherit pkgs; };
in
pkgs.testers.runNixOSTest {
  name = "nixtui-deploy";

  nodes.machine =
    { pkgs, ... }:
    {
      virtualisation.useBootLoader = true;
      virtualisation.useEFIBoot = true;
      boot.loader.systemd-boot.enable = true;
      boot.loader.efi.canTouchEfiVariables = true;

      environment.systemPackages = [ nixtui ];
      users.users.alice = {
        isNormalUser = true;
        extraGroups = [ "wheel" ];
      };
      security.sudo.wheelNeedsPassword = false;

      # the "new" systems nixtui will deploy
      specialisation.trial.configuration = {
        environment.etc."nixtui-marker".text = "trial";
      };
      specialisation.broken.configuration = {
        environment.etc."nixtui-marker".text = "broken";
        systemd.services.nixtui-fails = {
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "oneshot";
            ExecStart = "${pkgs.coreutils}/bin/false";
          };
        };
      };
    };

  testScript = ''
    machine.wait_for_unit("multi-user.target")
    # like a real system: the system profile points at the running generation
    machine.succeed("nix-env -p /nix/var/nix/profiles/system --set $(readlink -f /run/current-system)")
    base = machine.succeed("readlink -f /nix/var/nix/profiles/system").strip()
    trial = machine.succeed("readlink -f /run/current-system/specialisation/trial").strip()
    broken = machine.succeed("readlink -f /run/current-system/specialisation/broken").strip()

    def as_alice(cmd):
        return machine.execute(f"su - alice -c 'bash -c \"{cmd}\"' 2>&1")

    def profile():
        return machine.succeed("readlink -f /nix/var/nix/profiles/system").strip()

    with subtest("declining the trial switches back"):
        rc, out = as_alice(f"echo no | NIXTUI_TRIAL_SECONDS=60 nixtui activate {trial}")
        print(out)
        assert rc != 0, "declining should report that nothing was kept"
        machine.fail("test -e /etc/nixtui-marker")
        assert profile() == base

    with subtest("if nixtui dies during the trial, the watchdog switches back"):
        machine.succeed(
            "su - alice -c 'bash -c \"NIXTUI_TRIAL_SECONDS=25 nixtui activate " + trial + " < <(sleep 600)\"' >/tmp/act.log 2>&1 &"
        )
        machine.wait_until_succeeds("test -e /etc/nixtui-marker", timeout=120)
        machine.wait_until_succeeds("pgrep -x nixtui", timeout=30)
        machine.succeed("pkill -KILL -x nixtui")
        machine.succeed("test -e /etc/nixtui-marker")  # still on trial
        machine.wait_until_fails("test -e /etc/nixtui-marker", timeout=120)
        assert profile() == base
        print(machine.succeed("cat /tmp/act.log"))

    with subtest("an activation in which a service fails is reverted"):
        rc, out = as_alice(f"NIXTUI_TRIAL_SECONDS=60 nixtui activate {broken} < /dev/null")
        print(out)
        assert rc != 0, "a failing activation must be reported"
        machine.fail("test -e /etc/nixtui-marker")
        machine.fail("systemctl cat nixtui-fails.service")
        assert profile() == base

    with subtest("keep commits to the boot menu and survives a reboot"):
        rc, out = as_alice(f"echo keep | NIXTUI_TRIAL_SECONDS=60 nixtui activate {trial}")
        print(out)
        assert rc == 0, "keep should succeed"
        machine.succeed("test -e /etc/nixtui-marker")
        assert profile() == trial
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        machine.succeed("test -e /etc/nixtui-marker")
        assert machine.succeed("readlink -f /run/current-system").strip() == trial
  '';
}
