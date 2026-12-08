---
option: services.pulseaudio.enable
related: services.pipewire.enable, services.pipewire.pulse.enable
rank: 14
---

Runs PulseAudio, the older Linux sound server. Most new setups use PipeWire instead (`services.pipewire.enable` with `pulse.enable`), which runs PulseAudio programs too and adds better Bluetooth audio and screen sharing. Choose PulseAudio only if you have a specific reason. You cannot use both as sound server; NixOS refuses to build if PipeWire audio and PulseAudio are enabled together. Left off, sound depends on whether PipeWire is configured.

```nix
services.pulseaudio.enable = false;
```
