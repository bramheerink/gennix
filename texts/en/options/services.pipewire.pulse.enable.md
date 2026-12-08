---
option: services.pipewire.pulse.enable
related: services.pipewire.enable, services.pipewire.alsa.enable, services.pulseaudio.enable
rank: 9
---

Makes PipeWire pretend to be PulseAudio, the older sound server most Linux programs, browsers and volume controls still expect. With it on, those programs produce sound through PipeWire without noticing the difference. On a desktop you almost always want this on together with `services.pipewire.enable`. Left off, many apps will have no sound. Do not also enable `services.pulseaudio.enable`; the two conflict.

```nix
services.pipewire.pulse.enable = true;
```
