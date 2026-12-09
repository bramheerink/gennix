# The CLI end-to-end test (tests/cli-e2e.sh) on a fresh NixOS, as an ordinary
# user, without network: what a new user's machine looks like, and where CI
# can run it.
#
# Run: nix-build tests/e2e.nix
{ pkgs ? import <nixpkgs> { } }:
let
  gennix = import ../default.nix { inherit pkgs; };
in
pkgs.testers.runNixOSTest {
  name = "gennix-e2e";

  nodes.machine =
    { pkgs, ... }:
    {
      environment.systemPackages = [ gennix pkgs.git ];
      # not alice: the test adds alice to wheel, which must stay an Advanced change
      users.users.tester.isNormalUser = true;
      # an earlier system, for the generation list
      specialisation.earlier.configuration.environment.etc."earlier".text = "";
      # evaluating configurations inside the VM: nixpkgs in the store, memory
      nix.nixPath = [ "nixpkgs=${pkgs.path}" "nixos=${pkgs.path}" ];
      virtualisation.memorySize = 4096;
      virtualisation.cores = 2;
      virtualisation.writableStore = true;
    };

  testScript = ''
    machine.wait_for_unit("multi-user.target")
    # like a real system: the system profile points at the running generation,
    # with an earlier one to go back to
    machine.succeed("nix-env -p /nix/var/nix/profiles/system --set $(readlink -f /run/current-system/specialisation/earlier)")
    machine.succeed("nix-env -p /nix/var/nix/profiles/system --set $(readlink -f /run/current-system)")
    machine.succeed("cp ${./cli-e2e.sh} /tmp/cli-e2e.sh && chmod +rx /tmp/cli-e2e.sh")
    rc, out = machine.execute("su - tester -c 'bash /tmp/cli-e2e.sh ${gennix}/bin/gennix' 2>&1")
    print(out)
    assert rc == 0 and "checks passed" in out, "the end-to-end test did not pass"
  '';
}
