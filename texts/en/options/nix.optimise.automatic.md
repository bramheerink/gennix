---
option: nix.optimise.automatic
related: nix.optimise.dates, nix.settings.auto-optimise-store, nix.gc.automatic
rank: 6
---

Runs a scheduled job that finds identical files in the Nix store and replaces the copies with links to a single file, freeing disk space. Many packages share the same files, so the savings can be noticeable. It is off by default, which just means duplicates stay until you run `nix-store --optimise` yourself. The job runs at 03:45 by default. It is an alternative to `nix.settings.auto-optimise-store`, which does the same work during every build instead of on a timer.

```nix
nix.optimise.automatic = true;
```
