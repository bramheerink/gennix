---
option: services.xserver.videoDrivers
related: hardware.nvidia.open, hardware.graphics.enable, services.xserver.enable, nixpkgs.config.allowUnfree
rank: 8
---

Which graphics drivers the X server tries, in order. The default (`modesetting`, `fbdev`) works for most Intel and AMD graphics using the open-source drivers. Set it to `nvidia` for Nvidia's proprietary driver, which also requires allowing unfree software and usually `hardware.nvidia` settings. A wrong value can leave you with a black screen or no graphical login, though you can still boot an older generation from the boot menu.

```nix
services.xserver.videoDrivers = [ "nvidia" ];
```
