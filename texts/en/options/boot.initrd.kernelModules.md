---
option: boot.initrd.kernelModules
related: boot.initrd.availableKernelModules, boot.kernelModules, boot.blacklistedKernelModules
rank: 16
---

Drivers that are always loaded in the early startup system (initrd), whether or not matching hardware is detected. Use it for things that must be ready before the root disk is mounted, such as `dm-snapshot` for LVM, or a graphics driver like `amdgpu` so the screen switches to the right resolution early. Empty by default. Listing a module here does not stop it loading elsewhere; use `boot.blacklistedKernelModules` for that. A module that does not exist for your kernel can break the rebuild or leave the system unable to boot.

```nix
boot.initrd.kernelModules = [ "amdgpu" ];
```
