---
option: boot.loader.efi.canTouchEfiVariables
related: boot.loader.systemd-boot.enable, boot.loader.efi.efiSysMountPoint
rank: 21
---

Whether NixOS may write to the firmware's (UEFI) boot settings, so that it can register itself as a boot entry and put itself first in the boot order. On a normal UEFI install this is set to `true` by the installer. Leave it `false` when installing to a removable USB drive, in some virtual machines, or on firmware that misbehaves when its variables are written. If it is `false` on a machine that needs it, the firmware may not find NixOS and boot something else, or nothing at all.

```nix
boot.loader.efi.canTouchEfiVariables = true;
```
