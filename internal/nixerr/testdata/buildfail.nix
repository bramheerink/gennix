{ config, pkgs, lib, ... }:
{
  boot.loader.grub.enable = false; fileSystems."/" = { device = "none"; fsType = "tmpfs"; }; system.stateVersion = "26.11";
  environment.systemPackages = [ (pkgs.runCommand "my-tool" { } "echo compiling my-tool; echo error: missing header foo.h >&2; exit 2") ];
}
