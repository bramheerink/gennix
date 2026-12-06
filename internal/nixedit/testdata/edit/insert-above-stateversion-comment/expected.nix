{ ... }:
{
  networking.hostName = "box";

  time.timeZone = "UTC";
  # This value determines the NixOS release from which default
  # settings for stateful data were taken.
  system.stateVersion = "26.11";
}
