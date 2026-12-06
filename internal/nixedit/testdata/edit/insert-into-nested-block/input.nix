{ ... }:
{
  services.pipewire = {
    enable = true;
    alsa.enable = true;
  };
  system.stateVersion = "26.11";
}
