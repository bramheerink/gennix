---
option: boot.loader.systemd-boot.enable
related: boot.loader.efi.canTouchEfiVariables, boot.loader.systemd-boot.configurationLimit, boot.loader.grub.enable, boot.loader.timeout
rank: 23
---

Uses systemd-boot as the boot loader, the menu that appears when the computer starts and lets you choose which system version to boot. It works only on UEFI machines, which covers most computers from the last decade, and the installer usually turns it on there. Older BIOS machines need GRUB (`boot.loader.grub.enable`) instead. Only one boot loader should be enabled. Switching boot loaders on an installed system is risky: if it is set up wrong, the machine will not start, so keep a USB installer at hand.

```nix
boot.loader.systemd-boot.enable = true;
```
