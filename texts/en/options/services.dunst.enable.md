---
option: services.dunst.enable
related: services.dunst.settings, programs.sway.enable, programs.hyprland.enable
rank: 2
---

Runs Dunst, a lightweight notification daemon: the program that shows pop-up messages like new emails, finished downloads or volume changes. Full desktops such as GNOME and Plasma have their own and do not need it. It is mainly for window managers like Sway, Hyprland or i3, where no notifications appear at all until something like Dunst is running. Appearance is configured with `services.dunst.settings`.

```nix
services.dunst.enable = true;
```
