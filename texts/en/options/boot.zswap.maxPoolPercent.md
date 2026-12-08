---
option: boot.zswap.maxPoolPercent
related: boot.zswap.enable, boot.zswap.compressor
rank: 2
---

The largest share of your RAM, in percent, that zswap may use for its compressed cache. The NixOS default is `25`. A larger value keeps more swapped data in fast memory but leaves less for programs; a smaller value saves RAM but sends more to the slower swap disk. The module suggests 15 to 25 for desktops, 30 to 50 for low-memory machines and 10 to 20 for servers. Only matters when `boot.zswap.enable` is on. Very high values can increase memory pressure instead of relieving it.

```nix
boot.zswap.maxPoolPercent = 20;
```
