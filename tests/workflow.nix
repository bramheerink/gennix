# The whole flow of a new user, in a VM without network, as it was run on real
# hardware (docs/DESIGN.md, "tested on real hardware"):
#   /etc/nixos → gennix new → a package and a setting → apply, trial declined
#   → apply, kept → reboot → rollback → update while another system runs
#   (refused) → apply → update to a newer NixOS release (from a local stand-in
#   for channels.nixos.org), kept, root's channel moved along → reboot →
#   status says up to date.
#
# The VM's own /etc/nixos describes the VM (tests/workflow-machine.nix), so
# what gennix builds boots in it. Building happens inside the VM, offline: it
# carries the build inputs of NixOS's own glue (etc, units, initrd, …) for the
# systems gennix will build, not of every package (that would be 60 GB).
#
# Run: nix-build tests/workflow.nix
{ pkgs ? import <nixpkgs> { } }:
let
  inherit (pkgs) lib;
  gennix = import ../default.nix { inherit pkgs; };

  # /etc/nixos as the user has it
  configuration = pkgs.writeText "configuration.nix" ''
    { modulesPath, ... }:
    {
      imports = [
        (modulesPath + "/virtualisation/qemu-vm.nix")
        (modulesPath + "/testing/test-instrumentation.nix")
        ./machine.nix
      ];
      networking.hostName = "machine";
    }
  '';

  # what gennix will build from it, to know which build inputs the VM needs
  system = extra: (import (pkgs.path + "/nixos/lib/eval-config.nix") {
    inherit (pkgs.stdenv.hostPlatform) system;
    modules = [
      ({ modulesPath, ... }: {
        imports = [
          (modulesPath + "/virtualisation/qemu-vm.nix")
          (modulesPath + "/testing/test-instrumentation.nix")
          ./workflow-machine.nix
        ];
        networking.hostName = "machine";
      })
      extra
    ];
  }).config;
  changed = system ({ pkgs, ... }: {
    system.configurationRevision = "gennix:nuc:0000000";
    environment.systemPackages = [ pkgs.htop ];
    time.timeZone = lib.mkForce "Europe/Amsterdam";
  });
  # the inputs of NixOS's glue derivations (not of the packages: those exist)
  glueInputs = c:
    let
      b = c.system.build;
      drvs = [ b.toplevel b.etc c.system.path b.initialRamdisk b.bootStage2 b.installBootLoader ]
        ++ lib.attrValues (lib.filterAttrs (_: lib.isDerivation) b.units)
        ++ lib.filter lib.isDerivation (map (e: e.source) (lib.attrValues c.environment.etc));
      packages = c.environment.systemPackages;
    in
    map (d: d.inputDerivation) (lib.filter (d: d ? inputDerivation) drvs)
    # system-path links the outputs each package installs (out, man, …),
    # which buildEnv passes in a file that inputDerivation does not see
    ++ lib.concatMap (p: map (o: p.${o}) (p.meta.outputsToInstall or [ "out" ])) packages
    # NixOS's own tools carry the version and the configuration revision
    ++ map (p: p.inputDerivation)
      (lib.filter (p: lib.hasPrefix "nixos-" (p.pname or p.name or "") && p ? inputDerivation) packages);

  # the release the VM runs, and a newer one: the same NixOS code with
  # another version, so building it needs nothing the VM does not have
  ver = lib.trivial.release;
  now = "nixos-${lib.version}";
  newRev = "0123456789abcdef0123456789abcdef01234567";
  newSuffix = ".9999.${builtins.substring 0 12 newRev}";
  next = "nixos-${ver}${newSuffix}";
  channelFiles = name: suffix:
    pkgs.runCommand "${name}-channel" { nativeBuildInputs = [ pkgs.xz ]; } ''
      cp -r ${pkgs.path} ${name}
      chmod -R u+w ${name}
      ${lib.optionalString (suffix != null) ''
        echo -n '${suffix}' > ${name}/.version-suffix
        echo -n '${newRev}' > ${name}/.git-revision
      ''}
      mkdir -p $out
      cp ${name}/.git-revision $out/git-revision
      tar -cf - ${name} | xz -1 -T2 > $out/nixexprs.tar.xz
    '';
  releases = pkgs.linkFarm "releases" [
    { name = now; path = channelFiles now null; }
    { name = next; path = channelFiles next newSuffix; }
  ];

  # channels.nixos.org in miniature: /nixos-26.11[/…] redirects to the release
  # named in /srv/channel/current; /releases/<release>/<file> is the file
  channelServer = pkgs.writers.writePython3 "channel-server" { } ''
    import http.server
    import os

    RELEASES = "${releases}"
    CHANNEL = "/nixos-${ver}"


    class H(http.server.BaseHTTPRequestHandler):
        def answer(self, body):
            p = self.path
            if p == CHANNEL or p.startswith(CHANNEL + "/"):
                rel = open("/srv/channel/current").read().strip()
                loc = "http://127.0.0.1:8000/releases/" + rel + p[len(CHANNEL):]
                self.send_response(302)
                self.send_header("Location", loc)
                self.end_headers()
                return
            if p.startswith("/releases/"):
                f = os.path.join(RELEASES, p[len("/releases/"):].rstrip("/"))
                if os.path.isdir(f):  # the release's page
                    data = b"release"
                    self.send_response(200)
                    self.send_header("Content-Length", str(len(data)))
                    self.end_headers()
                    if body:
                        self.wfile.write(data)
                    return
                if os.path.isfile(f):
                    data = open(f, "rb").read()
                    self.send_response(200)
                    self.send_header("Content-Length", str(len(data)))
                    self.end_headers()
                    if body:
                        self.wfile.write(data)
                    return
            self.send_error(404)

        def do_GET(self):
            self.answer(True)

        def do_HEAD(self):
            self.answer(False)


    http.server.ThreadingHTTPServer(("127.0.0.1", 8000), H).serve_forever()
  '';
in
pkgs.testers.runNixOSTest {
  name = "gennix-workflow";

  nodes.machine = {
    imports = [ ./workflow-machine.nix ];
    virtualisation.vlans = [ ]; # no test network: the initrd stays /etc/nixos's
    nix.settings = {
      substituters = lib.mkForce [ ];
      hashed-mirrors = null;
      connect-timeout = 1;
    };
    system.extraDependencies = [ gennix pkgs.htop releases channelServer ] ++ glueInputs changed;
  };

  testScript = ''
    G = "${gennix}/bin/gennix"

    def alice(cmd, answers=""):
        """run gennix as alice; returns its output, fails the test on an error"""
        pipe = f"printf '{answers}' | " if answers else ""
        return machine.succeed(f"su - alice -c \"{pipe}GENNIX_CHANNELS=http://127.0.0.1:8000 {G} {cmd}\" 2>&1")

    def running():
        return machine.succeed("readlink -f /run/current-system").strip()

    def serve():
        machine.succeed("systemd-run --unit=channel-server ${channelServer}")
        machine.wait_for_open_port(8000)

    def reboot():
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        serve()

    machine.wait_for_unit("multi-user.target")
    machine.succeed("mkdir -p /srv/channel && echo ${now} > /srv/channel/current")
    serve()

    with subtest("a machine installed the usual way: /etc/nixos and root's channel"):
        machine.succeed("nix-channel --add http://127.0.0.1:8000/nixos-${ver} nixos && nix-channel --update nixos")
        machine.succeed("mkdir -p /etc/nixos")
        machine.copy_from_host("${configuration}", "/etc/nixos/configuration.nix")
        machine.copy_from_host("${./workflow-machine.nix}", "/etc/nixos/machine.nix")
        machine.succeed("nix-env -p /nix/var/nix/profiles/system --set $(readlink -f /run/current-system)")
        installed = running()

    with subtest("gennix new copies it; every change is a verified version"):
        print(alice("new nuc"))
        print(alice("pkg add htop"))
        print(alice("set time.timeZone Europe/Amsterdam"))
        assert "time.timeZone" in alice("history")

    with subtest("apply, trial declined: the installed system runs again"):
        rc, out = machine.execute(f"su - alice -c \"printf 'no\\\\n' | GENNIX_CHANNELS=http://127.0.0.1:8000 {G} apply\" 2>&1")
        print(out)
        assert rc != 0 and "not kept" in out, "a declined trial is reported, not success"
        assert "software + 1: htop" in out, "the preview names the new software"
        assert running() == installed, "declining must switch back"
        machine.fail("command -v htop")

    with subtest("apply, kept: it runs, is the boot default, and survives a reboot"):
        print(alice("apply", "keep\\n"))
        kept = running()
        assert kept != installed
        machine.succeed("command -v htop")
        machine.succeed("readlink /etc/localtime | grep -q Europe/Amsterdam")
        reboot()
        assert running() == kept, "after a reboot the kept system runs"
        assert "up to date" in alice("status")

    with subtest("rollback, kept: back on the installed system"):
        print(alice("rollback", "yes\\nkeep\\n"))
        assert running() == installed
        machine.fail("command -v htop")
        assert "deploy to apply it" in alice("status")

    with subtest("update while another system runs is refused"):
        machine.succeed("echo ${next} > /srv/channel/current")
        rc, out = machine.execute(f"su - alice -c \"printf 'yes\\nkeep\\n' | GENNIX_CHANNELS=http://127.0.0.1:8000 {G} update\" 2>&1")
        print(out)
        assert rc != 0 and "Deploy it first" in out
        assert running() == installed

    with subtest("update to the newer release, kept; root's channel follows"):
        print(alice("apply", "keep\\n"))
        assert "newer NixOS" in alice("status --fresh")
        print(alice("update", "yes\\nkeep\\n"))
        assert "${newSuffix}" in machine.succeed("nixos-version")
        assert "${newSuffix}" == machine.succeed("cat /nix/var/nix/profiles/per-user/root/channels/nixos/.version-suffix").strip()
        reboot()
        assert "${newSuffix}" in machine.succeed("nixos-version")
        machine.succeed("command -v htop")
        status = alice("status --fresh")
        print(status)
        assert "up to date" in status and "newer NixOS" not in status
  '';
}
