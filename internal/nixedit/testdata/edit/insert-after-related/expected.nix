{ ... }:
{
  networking.hostName = "box";
  services.openssh.enable = true;
  services.printing.enable = true;
  services.avahi.enable = true;

  users.users.alice.isNormalUser = true;
  system.stateVersion = "26.11";
}
