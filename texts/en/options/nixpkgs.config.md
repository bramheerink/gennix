---
option: nixpkgs.config
related: nixpkgs.overlays, environment.systemPackages
rank: 24
---

General settings for the package collection your system is built from. The setting newcomers need most is `allowUnfree`: by default NixOS refuses to install software with non-free licenses, such as Steam, Discord, Chrome or NVIDIA drivers, and the rebuild fails with an error until you allow it. Other settings here control things like allowing packages marked as broken or insecure. Left empty, you only get free software and packages that are known to build.

```nix
nixpkgs.config.allowUnfree = true;
```
