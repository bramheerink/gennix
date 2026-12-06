{ ... }:
{
  services.openssh.extraConfig = ''
    ClientAliveInterval 60
  '';
}
