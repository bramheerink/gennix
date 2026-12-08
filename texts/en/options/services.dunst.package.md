---
option: services.dunst.package
related: services.dunst.enable, services.dunst.settings
rank: 2
---

Which Dunst package to install for the notification daemon. The default is the standard Dunst from your NixOS release, built with both X11 and Wayland support, which suits nearly everyone. Leaving it alone means you get updates together with the rest of your system. You would only change it to use a custom or modified build. Has no effect unless `services.dunst.enable` is on.

```nix
services.dunst.package = pkgs.dunst;
```
