---
option: nix.settings.max-jobs
related: nix.settings.cores, nix.settings
rank: 2
---

How many packages Nix builds at the same time. The default `auto` uses one job per logical CPU core. You can lower it if builds make the machine unusable or run out of memory, or set it to `0` so nothing is built locally and everything comes from remote builders. Setting it to `0` without remote builders set up means any package that is not available pre-built cannot be installed, so rebuilds fail.

```nix
nix.settings.max-jobs = 4;
```
