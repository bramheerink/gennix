---
option: nixpkgs.hostPlatform
related: nixpkgs.buildPlatform, nixpkgs.config
rank: 20
---

Tells NixOS what kind of computer the system will run on, for example `x86_64-linux` for a normal PC or `aarch64-linux` for many ARM boards. The installer writes the correct value into `hardware-configuration.nix`, and you should not change it. Setting it to the wrong architecture means everything is built for a different kind of processor, and the resulting system will not boot or run on your machine. It is only changed deliberately when building a system for another machine (cross-compiling).

```nix
nixpkgs.hostPlatform = "x86_64-linux";
```
