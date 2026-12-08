---
option: hardware.nvidia.package
related: hardware.nvidia.branch, hardware.nvidia.open, boot.kernelPackages, services.xserver.videoDrivers
rank: 3
---

Which NVIDIA driver version to install. By default it follows `hardware.nvidia.branch`, which is `"stable"`, and is built for your current kernel. NixOS recommends changing the branch rather than this option. Set it directly when your card needs a legacy driver, for example `legacy_470` for older cards, and pick it from `config.boot.kernelPackages.nvidiaPackages` so it matches your kernel. A driver that does not support your card or kernel will fail to build or leave you without a graphical desktop.

```nix
hardware.nvidia.package = config.boot.kernelPackages.nvidiaPackages.legacy_470;
```
