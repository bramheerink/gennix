---
option: programs.sway.enable
related: programs.hyprland.enable, services.dunst.enable, services.displayManager.defaultSession
rank: 5
---

Installs Sway, a tiling window manager for Wayland that works like the popular i3. Windows are arranged automatically and everything is controlled with the keyboard. NixOS adds it as a session you can pick on the login screen, or you can start it from a text console with `sway`. It is not a full desktop: you configure it by copying `/etc/sway/config` to `~/.config/sway/config`. Leave it off unless you want a tiling setup.

```nix
programs.sway.enable = true;
```
