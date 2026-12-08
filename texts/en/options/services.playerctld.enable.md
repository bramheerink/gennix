---
option: services.playerctld.enable
related: programs.hyprland.enable, programs.sway.enable
rank: 2
---

playerctld is a small background helper that keeps track of which media player (Spotify, a browser video, mpv and so on) you used most recently. Media keys and status-bar widgets that use `playerctl` can then control the right player. It runs per user after login. Useful on minimal window manager setups like Hyprland, Sway or i3; full desktops such as GNOME and KDE handle media keys themselves. Leave it off if your media keys already work.

```nix
services.playerctld.enable = true;
```
