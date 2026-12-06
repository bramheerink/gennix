{ config, pkgs, lib, ... }:
{
  boot.loader.grub.enable = false; fileSystems."/" = { device = "none"; fsType = "tmpfs"; }; system.stateVersion = "26.11";
  services.openssh.enable = "yes";
}
