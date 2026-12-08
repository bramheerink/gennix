---
option: zramSwap.enable
related: zramSwap.memoryPercent, swapDevices, boot.resumeDevice
rank: 6
---

Creates swap space in your RAM itself, compressed by the zram kernel module. When memory runs low, the system compresses rarely used data instead of writing it to a slow disk, which keeps the machine responsive and often lets you run more programs. It works with or without a normal swap partition; zram gets a higher priority by default. A good choice for laptops and machines with little RAM. Left off, no compressed RAM swap exists. Note that zram cannot be used for hibernation.

```nix
zramSwap.enable = true;
```
