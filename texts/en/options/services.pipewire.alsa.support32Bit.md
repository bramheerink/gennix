---
option: services.pipewire.alsa.support32Bit
related: services.pipewire.alsa.enable, programs.steam.enable
rank: 9
---

Adds the 32-bit version of PipeWire's ALSA support on a 64-bit system, so older 32-bit programs, including many Windows games run through Steam or Wine, can play sound. Without it, those programs may run silently. It only matters when `services.pipewire.alsa.enable` is on. If you play games, turning it on is a good idea; otherwise you can leave it off.

```nix
services.pipewire.alsa.support32Bit = true;
```
