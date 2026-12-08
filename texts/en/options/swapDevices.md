---
option: swapDevices
related: zramSwap.enable, boot.resumeDevice, fileSystems
rank: 5
---

Swap space is disk space the system uses as overflow when RAM fills up, and it is needed for hibernation. This list names the swap partitions or swap files to use, each by `device` path or `label`. The installer usually fills this in `hardware-configuration.nix`. You can also create a swap file by giving a path plus a `size` in megabytes. A wrong device path makes the boot wait for a device that never appears, which can delay or stall startup; pointing it at a data partition can destroy that data.

```nix
swapDevices = [ { device = "/var/lib/swapfile"; size = 8192; } ];
```
