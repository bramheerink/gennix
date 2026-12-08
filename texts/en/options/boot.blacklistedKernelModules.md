---
option: boot.blacklistedKernelModules
related: boot.kernelModules, boot.extraModprobeConfig, boot.initrd.availableKernelModules
rank: 2
---

A list of kernel drivers (modules) that Linux should not load on its own when it detects hardware. People use it to stop a misbehaving or conflicting driver, for example blocking the open-source `nouveau` driver when using the NVIDIA one, or disabling a noisy PC speaker. By default nothing is blocked. Be careful: blocking the driver for your disk controller, network card or graphics can leave you without storage, network or a working screen after the next boot, so only list modules you know you do not need.

```nix
boot.blacklistedKernelModules = [ "nouveau" "pcspkr" ];
```
