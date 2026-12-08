---
option: hardware.nvidia.powerManagement.enable
related: hardware.nvidia.powerManagement.finegrained, services.xserver.videoDrivers
rank: 3
---

Enables NVIDIA's experimental power management, which saves the graphics card's memory contents when the computer sleeps or hibernates. Turn it on if your desktop shows glitches, a black screen or corrupted graphics after waking from sleep. Off by default because NVIDIA marks it as experimental. It can itself cause problems with suspend on some systems, so if sleep gets worse after enabling it, turn it off again.

```nix
hardware.nvidia.powerManagement.enable = true;
```
