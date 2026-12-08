---
option: boot.kernelPackages
related: boot.kernelParams, boot.extraModulePackages, boot.kernelModules
rank: 14
---

Chooses which Linux kernel version your system runs, together with the drivers built for it. The default, `pkgs.linuxPackages`, is a long-term-support kernel that is well tested. Switch to `pkgs.linuxPackages_latest` if very new hardware is not working, or to a specific version if a driver needs it. Out-of-tree drivers such as NVIDIA or ZFS must support the chosen kernel, or the rebuild fails. A kernel that does not work with your hardware can leave the machine unbootable; pick the previous generation in the boot menu to recover.

```nix
boot.kernelPackages = pkgs.linuxPackages_latest;
```
