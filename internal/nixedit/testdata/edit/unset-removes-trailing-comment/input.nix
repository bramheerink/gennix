{ ... }:
{
  networking.hostName = "box";
  services.printing.enable = true; # for the office printer
  system.stateVersion = "26.11";
}
