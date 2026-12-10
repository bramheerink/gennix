# The machine of tests/workflow.nix: the test VM is built from it, and its
# /etc/nixos uses it too, so what gennix builds from /etc/nixos boots in the
# same VM (same kernel, initrd and disks) and survives a reboot.
{ lib, ... }:
{
  virtualisation.useBootLoader = true;
  virtualisation.cores = 2;
  virtualisation.memorySize = 4096;
  virtualisation.diskSize = 8192;
  # the store on the disk: what gennix builds must survive a reboot
  virtualisation.writableStoreUseTmpfs = false;
  # the disk image is only as large as the store it starts with: let the
  # root partition grow to diskSize at boot, so gennix has room to build
  boot.growPartition = true;
  virtualisation.fileSystems."/".autoResize = true;
  virtualisation.useEFIBoot = true;
  boot.loader.systemd-boot.enable = true;
  boot.loader.efi.canTouchEfiVariables = true;
  documentation.enable = false;
  # as the test framework sets them for the VM
  documentation.man.enable = false;
  documentation.info.enable = false;
  documentation.doc.enable = false;
  documentation.nixos.enable = false;
  time.timeZone = "America/Chicago";
  users.users.alice = {
    isNormalUser = true;
    extraGroups = [ "wheel" ];
  };
  security.sudo.wheelNeedsPassword = false;
  system.stateVersion = lib.trivial.release;
}
