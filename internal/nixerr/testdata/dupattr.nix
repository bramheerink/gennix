{ ... }:
{
  boot.loader.grub.enable = false; fileSystems."/" = { device = "none"; fsType = "tmpfs"; }; system.stateVersion = "26.11";
  time.timeZone = "UTC";
  time.timeZone = "Europe/Amsterdam";
}
