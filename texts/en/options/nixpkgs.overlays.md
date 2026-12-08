---
option: nixpkgs.overlays
related: nixpkgs.config
rank: 8
---

Overlays are a way to change or add packages in the package collection itself, for example patching a program or swapping in a newer version, so that every part of the system sees the modified package. It is an advanced, Nix-heavy feature; leave it empty unless you are following a specific guide. A faulty overlay can make the whole configuration fail to build, or force large amounts of software to be compiled locally instead of downloaded, which can take hours.

```nix
nixpkgs.overlays = [ (final: prev: { htop = prev.htop.override { sensorsSupport = false; }; }) ];
```
