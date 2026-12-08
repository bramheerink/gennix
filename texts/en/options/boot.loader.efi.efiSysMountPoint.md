---
option: boot.loader.efi.efiSysMountPoint
related: boot.loader.efi.canTouchEfiVariables, boot.loader.systemd-boot.enable, fileSystems.<name>.device
rank: 4
---

The folder where the EFI System Partition, the small partition the firmware reads boot files from, is mounted. NixOS writes the boot loader and kernels there. The default `/boot` matches what the installer sets up. Change it only if your EFI partition is mounted somewhere else, for example `/boot/efi`, and make sure a matching `fileSystems` entry exists. If this path does not point at the real EFI partition, updates go to the wrong place and the machine may keep booting an old system or fail to boot.

```nix
boot.loader.efi.efiSysMountPoint = "/boot/efi";
```
