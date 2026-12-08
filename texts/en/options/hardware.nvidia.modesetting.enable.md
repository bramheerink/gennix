---
option: hardware.nvidia.modesetting.enable
related: services.xserver.videoDrivers, hardware.nvidia.open, hardware.nvidia.package
rank: 7
---

Turns on kernel modesetting for the NVIDIA proprietary driver, which lets the kernel control screen resolution and display setup. It is required for Wayland desktops and fixes screen tearing in some laptop setups that use PRIME. With driver version 535 or newer it is on by default; older drivers leave it off. Leave it at the default in most cases. Turning it off on a modern driver is likely to break Wayland sessions and can leave you with a black screen at login.

```nix
hardware.nvidia.modesetting.enable = true;
```
