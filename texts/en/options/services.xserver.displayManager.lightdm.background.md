---
option: services.xserver.displayManager.lightdm.background
related: services.xserver.displayManager.lightdm.enable, services.xserver.displayManager.lightdm.greeters.slick.enable
rank: 2
---

The background picture or solid color shown on the LightDM login screen. Give either a path to an image file or a color in `#RRGGBB` form. By default it uses a plain dark gray NixOS wallpaper. Purely cosmetic. If the image path does not exist or cannot be read by the login screen, you usually get a plain background instead. Some greeters have their own background setting that may take precedence.

```nix
services.xserver.displayManager.lightdm.background = "#1e1e2e";
```
