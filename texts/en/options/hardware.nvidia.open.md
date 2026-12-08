---
option: hardware.nvidia.open
related: services.xserver.videoDrivers, hardware.nvidia.package, hardware.nvidia.modesetting.enable
rank: 8
---

Chooses between NVIDIA's open-source kernel driver (`true`) and the older closed one (`false`). For driver version 560 and newer you must set it yourself; leaving it unset makes the rebuild stop with an error asking you to choose. NixOS suggests `true` for Turing and newer cards (RTX series and GTX 16xx) and `false` for older cards. Picking the open driver on an older card that it does not support can leave you without working graphics, so check your card's generation first.

```nix
hardware.nvidia.open = true;
```
