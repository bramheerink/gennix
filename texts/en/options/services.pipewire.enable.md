---
option: services.pipewire.enable
related: services.pipewire.pulse.enable, services.pipewire.alsa.enable, services.pulseaudio.enable, security.rtkit.enable
rank: 9
---

PipeWire is the modern Linux service that handles sound and screen sharing. Enabling it is the usual way to get audio on NixOS, and it also makes screen sharing work on Wayland desktops. For normal desktop sound, also turn on `services.pipewire.pulse.enable` and `services.pipewire.alsa.enable`. WirePlumber, which picks your speakers and microphones, comes along automatically. It cannot be used as your sound server at the same time as `services.pulseaudio.enable`; the build will fail if both are on.

```nix
services.pipewire.enable = true;
```
