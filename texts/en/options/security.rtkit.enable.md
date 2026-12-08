---
option: security.rtkit.enable
related: services.pipewire.enable, security.polkit.enable
rank: 7
---

RealtimeKit is a small service that grants programs higher scheduling priority when they ask for it. Audio systems like PipeWire and PulseAudio use it to avoid crackling and dropouts under load, and Hyprland uses it too. It is recommended whenever you use PipeWire for sound. Without it, audio usually still works, but you may hear glitches when the computer is busy.

```nix
security.rtkit.enable = true;
```
