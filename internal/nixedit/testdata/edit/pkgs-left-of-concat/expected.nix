{ pkgs, lib, config, ... }:
{
  environment.systemPackages = with pkgs; [
    git
    htop
  ] ++ lib.optionals config.services.xserver.enable [ firefox ];
}
