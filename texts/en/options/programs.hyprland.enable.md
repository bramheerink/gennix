---
option: programs.hyprland.enable
related: services.displayManager.sddm.enable, services.dunst.enable, programs.sway.enable, services.displayManager.defaultSession
rank: 5
---

Installs Hyprland, a tiling window manager for Wayland with animations and lots of customization, and adds it as a session you can choose on the login screen. NixOS also sets up the screen-sharing portal and other pieces it needs. Hyprland is not a full desktop: you configure it in `~/.config/hypr/hyprland.conf` and add your own bar, launcher and notifications. If enabled without a login manager, you start it from a text console with `start-hyprland`.

```nix
programs.hyprland.enable = true;
```
