---
option: hardware.nvidia.nvidiaSettings
related: services.xserver.videoDrivers, hardware.nvidia.package
rank: 2
---

Installs `nvidia-settings`, NVIDIA's graphical tool for viewing your graphics card status and changing display and driver settings. On by default when the NVIDIA driver is used. Turn it off if you never use it and want a slightly smaller system. Settings changed in the tool are not part of your NixOS configuration and may not survive in the same way, so prefer NixOS options where they exist.

```nix
hardware.nvidia.nvidiaSettings = false;
```
