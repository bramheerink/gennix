---
option: services.xserver.displayManager.lightdm.greeters.slick.enable
related: services.xserver.displayManager.lightdm.enable, services.xserver.displayManager.lightdm.background
rank: 2
---

Uses Slick Greeter as the look of the LightDM login screen. It is the polished greeter used by Linux Mint, with a centered user list and background image, instead of LightDM's plainer default GTK greeter. Only relevant when `services.xserver.displayManager.lightdm.enable` is on. Purely about appearance; leaving it off keeps the default greeter, which works fine.

```nix
services.xserver.displayManager.lightdm.greeters.slick.enable = true;
```
