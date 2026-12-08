---
option: boot.zswap.enable
related: swapDevices, zramSwap.enable, boot.zswap.compressor, boot.zswap.maxPoolPercent
rank: 2
---

Turns on zswap, a compressed cache in RAM that sits in front of your swap. Memory pages that would be written to the swap disk are first compressed and kept in memory, so the system slows down less when RAM runs low. Off by default. It requires a real swap partition or file in `swapDevices`, and it cannot be combined with `zramSwap.enable`; NixOS refuses to build if both are on. It also takes some CPU and memory. Leaving it off is fine on machines with plenty of RAM.

```nix
boot.zswap.enable = true;
```
