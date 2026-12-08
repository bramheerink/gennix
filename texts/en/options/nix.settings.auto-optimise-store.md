---
option: nix.settings.auto-optimise-store
related: nix.optimise.automatic, nix.gc.automatic
rank: 9
---

When on, Nix checks every new file added to the store and, if an identical file already exists, keeps only one copy and links to it. This saves disk space continuously, at the cost of slightly slower builds and downloads. Off by default. It only handles files added after you turn it on; to clean up duplicates already in the store, run `nix-store --optimise` once yourself or use `nix.optimise.automatic`. It is generally safe to leave on.

```nix
nix.settings.auto-optimise-store = true;
```
