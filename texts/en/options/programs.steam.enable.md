---
option: programs.steam.enable
related: nixpkgs.config, programs.steam.remotePlay.openFirewall, programs.gamemode.enable, hardware.graphics.enable32Bit
rank: 7
---

Installs Steam, Valve's game store and launcher, along with what it needs on NixOS: 32-bit graphics support, 32-bit audio support when PipeWire or PulseAudio is used, and access rules for Steam controllers and VR headsets. Installing Steam as a plain package usually does not work, so use this option. Steam is non-free software, so `nixpkgs.config.allowUnfree` must be enabled. Firewall openings for Remote Play are separate options.

```nix
programs.steam.enable = true;
```
