{ ... }:
{
  services.pipewire = {
    enable = true;
    alsa.enable = true;
    jack.enable = true;
  };
  system.stateVersion = "26.11";
}
