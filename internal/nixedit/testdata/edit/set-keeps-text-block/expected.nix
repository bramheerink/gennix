{ ... }:
{
  services.openssh.extraConfig = ''
    ClientAliveInterval 120
    MaxSessions 4
  '';
}
