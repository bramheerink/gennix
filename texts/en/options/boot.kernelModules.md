---
option: boot.kernelModules
related: boot.extraModulePackages, boot.initrd.kernelModules, boot.blacklistedKernelModules
rank: 24
---

Kernel drivers to load during the second part of boot, after the root disk is mounted. Use it for hardware or features that are not loaded automatically, for example `kvm-intel` or `kvm-amd` for virtual machines, or a driver you added through `boot.extraModulePackages`. The installer often puts a few entries in `hardware-configuration.nix`. Drivers needed to mount the root disk do not belong here; they go in the initrd options. A misspelled or missing module does not stop the rebuild; it simply fails to load at boot and the feature it provides is missing.

```nix
boot.kernelModules = [ "kvm-amd" ];
```
