---
option: boot.binfmt.emulatedSystems
related: nix.settings.extra-platforms, boot.kernelPackages
rank: 6
---

Lets this machine run programs built for other processor types, such as running ARM (`aarch64-linux`) programs on a normal Intel or AMD PC, through emulation. It also tells Nix that it may build software for those systems, which is handy when preparing an image for a Raspberry Pi. Emulated programs run much slower than native ones. Leave the list empty if you only run software for your own processor. Adding an entry is harmless to booting, but cross-builds done this way can pick up subtle differences, so it is mainly a convenience for occasional builds.

```nix
boot.binfmt.emulatedSystems = [ "aarch64-linux" ];
```
