---
option: boot.zswap.compressor
related: boot.zswap.enable, boot.zswap.maxPoolPercent
rank: 2
---

The compression method zswap uses to shrink memory pages before they would be written to swap. The default `"zstd"` packs data tightly, fitting more into the cache. `"lz4"` is faster but saves less space, which can feel snappier on slower CPUs. `"lzo"` is a middle ground, and `"842"` only helps on hardware with special acceleration. This matters only when `boot.zswap.enable` is on. The chosen method must be available in your kernel; most people never need to change it.

```nix
boot.zswap.compressor = "lz4";
```
