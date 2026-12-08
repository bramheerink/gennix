---
option: zramSwap.memoryPercent
related: zramSwap.enable, swapDevices
rank: 2
---

How much data the compressed RAM swap may hold, as a percentage of your total memory. The default, `50`, allows half your RAM worth of uncompressed data. Because the data is compressed, it uses less real memory than this number, and only as much as is actually swapped out. Raise it on machines with little RAM to fit more; lower it if you want to leave more memory untouched. Only has an effect when `zramSwap.enable` is on. Very high values can push the system into heavy compression work and slowdowns under memory pressure.

```nix
zramSwap.memoryPercent = 25;
```
