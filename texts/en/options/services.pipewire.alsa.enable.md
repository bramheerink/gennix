---
option: services.pipewire.alsa.enable
related: services.pipewire.enable, services.pipewire.alsa.support32Bit, services.pipewire.pulse.enable
rank: 9
---

Routes sound from programs that talk directly to ALSA, the low-level Linux sound interface, through PipeWire. Without it, such programs may grab the sound card exclusively or produce no sound at all while PipeWire is running. Most PipeWire setups should turn this on together with `services.pipewire.pulse.enable`. It requires `services.pipewire.enable`. For 32-bit programs such as many games in Steam, also enable `services.pipewire.alsa.support32Bit`.

```nix
services.pipewire.alsa.enable = true;
```
