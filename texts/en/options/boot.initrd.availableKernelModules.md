---
option: boot.initrd.availableKernelModules
related: boot.initrd.kernelModules, boot.kernelModules, fileSystems.<name>.device
rank: 24
---

Drivers placed in the small startup system (the initrd) that runs before your real disk is mounted. They are loaded only when matching hardware is found. This list must include the drivers needed to reach your root disk, such as `nvme`, `ahci`, `xhci_pci` or `usb_storage`. The installer writes the right values into `hardware-configuration.nix`, so you rarely touch this by hand. If a needed disk or controller driver is missing, the machine stops early in boot because it cannot find the root file system.

```nix
boot.initrd.availableKernelModules = [ "nvme" "xhci_pci" "ahci" "usb_storage" ];
```
