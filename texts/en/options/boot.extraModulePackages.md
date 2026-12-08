---
option: boot.extraModulePackages
related: boot.kernelModules, boot.kernelPackages, boot.extraModprobeConfig
rank: 12
---

Extra kernel driver packages that are not part of the standard Linux kernel, such as some Wi-Fi drivers or the `v4l2loopback` virtual webcam. They must be built for the exact kernel you run, so they are normally taken from `config.boot.kernelPackages`. Empty by default. Adding a package only makes the driver available; you usually also list its name in `boot.kernelModules` so it loads at boot. A driver that does not support your kernel version can make the system rebuild fail, and a faulty one can crash the kernel.

```nix
boot.extraModulePackages = [ config.boot.kernelPackages.v4l2loopback ];
```
