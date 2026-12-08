---
option: services.pipewire.wireplumber.enable
related: services.pipewire.enable, services.pipewire.pulse.enable
rank: 6
---

WirePlumber is the session manager for PipeWire: it decides which speakers, headphones and microphones are used, and switches automatically when you plug something in. It is on automatically whenever PipeWire is enabled, and you should normally leave it that way. Turning it off without providing another session manager leaves PipeWire running but without anything connecting apps to your devices, so you will likely hear nothing.

```nix
services.pipewire.wireplumber.enable = true;
```
