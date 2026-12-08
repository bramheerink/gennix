---
option: boot.loader.systemd-boot.memtest86.enable
related: boot.loader.systemd-boot.enable, boot.loader.timeout
rank: 2
---

Adds a Memtest86+ entry to the systemd-boot menu. Memtest86+ is a small program that checks your RAM for faults, useful when you get random crashes or corrupted files and suspect bad memory. Off by default. Turning it on only adds a menu item and a small file on the boot partition; normal booting is unchanged. Run the test from the menu and let it go for at least one full pass, which can take a long time on machines with a lot of memory.

```nix
boot.loader.systemd-boot.memtest86.enable = true;
```
