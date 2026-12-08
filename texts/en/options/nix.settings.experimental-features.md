---
option: nix.settings.experimental-features
related: nix.settings, nix.registry, nix.package
rank: 10
---

Switches on Nix features that are still marked experimental. The most common use by far is enabling `nix-command` and `flakes`, which unlocks the newer `nix` command and flake-based configurations that many guides assume. Left empty, only the classic commands are available, and guides that use `nix run` or `nix develop` will fail with an error. Experimental features can change between Nix versions, so a value that works today may print warnings or behave differently after an upgrade.

```nix
nix.settings.experimental-features = [ "nix-command" "flakes" ];
```
