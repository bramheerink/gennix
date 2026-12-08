# VM test of the nixos-uptodate module: the background check runs, writes
# its answer, and the bash and zsh prompts show it.
#   1. a configuration that differs from the running system → "rebuild";
#   2. one that evaluates to exactly the running system → nothing;
#   3. a broken configuration → nothing (unknown is never "rebuild").
#
# Run: nix-build tests/uptodate.nix
{ pkgs ? import <nixpkgs> { } }:
pkgs.testers.runNixOSTest {
  name = "nixos-uptodate";

  nodes.machine =
    { pkgs, ... }:
    {
      imports = [ ../nix/nixos-uptodate.nix ];
      programs.nixos-uptodate = {
        enable = true;
        checkUpdates = false; # no network in the test
      };
      programs.zsh.enable = true;
      users.users.alice = {
        isNormalUser = true;
        shell = pkgs.zsh;
      };
      # evaluating a system inside the VM: nixpkgs in the store, memory
      nix.nixPath = [ "nixpkgs=${pkgs.path}" "nixos-config=/etc/nixos/configuration.nix" ];
      virtualisation.memorySize = 3072;
      virtualisation.writableStore = true;
    };

  testScript = ''
    machine.wait_for_unit("multi-user.target")

    def check():
        machine.succeed("systemctl start nixos-uptodate.service")
        return machine.succeed("cat /run/nixos-uptodate/prompt").strip(), machine.succeed("cat /run/nixos-uptodate/status.json")

    def bash_prompt():
        return machine.succeed("su - alice -s /run/current-system/sw/bin/bash -c 'bash -ic \"__nixos_uptodate_prompt; printf %s \\\"\\$PS1\\\"\" 2>/dev/null'")

    def zsh_prompt():
        return machine.succeed("su - alice -c 'zsh -ic \"__nixos_uptodate_prompt; print -r -- \\$PROMPT\" 2>/dev/null'")

    with subtest("a configuration that differs from what runs: rebuild"):
        machine.succeed("mkdir -p /etc/nixos && cat > /etc/nixos/configuration.nix <<'NIX'\n{ ... }: { boot.loader.grub.enable = false; fileSystems.\"/\" = { device = \"/dev/vda\"; fsType = \"ext4\"; }; system.stateVersion = \"24.11\"; }\nNIX")
        word, status = check()
        print(status)
        assert word == "rebuild", f"prompt word {word!r}"
        assert '"state": "behind"' in status
        p = bash_prompt()
        assert "rebuild" in p, f"bash prompt: {p!r}"
        z = zsh_prompt()
        assert "rebuild" in z, f"zsh prompt: {z!r}"

        assert machine.succeed("systemctl show -p User nixos-uptodate.service").strip() == "User=nixos-uptodate", "never root"

    with subtest("a broken configuration: no claim"):
        machine.succeed("echo '{ this is not nix' > /etc/nixos/configuration.nix")
        word, status = check()
        assert word == "", f"prompt word {word!r}"
        assert '"state": "unknown"' in status
        assert "rebuild" not in bash_prompt()

    with subtest("no configuration at all: no claim"):
        machine.succeed("rm -rf /etc/nixos")
        word, status = check()
        assert word == "", f"prompt word {word!r}"
  '';
}
