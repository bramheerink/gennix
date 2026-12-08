---
option: nix.registry
related: nix.settings.experimental-features, nix.nixPath
rank: 2
---

A system-wide list of short names for flakes, the newer way of referring to Nix projects. When you type something like `nix run nixpkgs#hello`, the name `nixpkgs` is looked up here. Entries you add apply to every user on the machine. Most people leave it alone; flake users often pin `nixpkgs` here so command-line tools use the same package versions as the system. Only relevant if flakes are enabled through `nix.settings.experimental-features`.

```nix
nix.registry.nixpkgs.to = { type = "github"; owner = "NixOS"; repo = "nixpkgs"; ref = "nixos-unstable"; };
```
