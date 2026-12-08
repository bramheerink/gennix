---
option: services.xserver.windowManager.bspwm.enable
related: services.xserver.enable, services.xserver.windowManager.bspwm.configFile, services.picom.enable, services.xserver.displayManager.lightdm.enable
rank: 2
---

bspwm is a tiling window manager: windows are arranged automatically side by side instead of overlapping, and you control everything with the keyboard. It is minimal and is usually combined with sxhkd for keyboard shortcuts, a status bar, and optionally picom for effects. It is configured through shell scripts (`bspwmrc`). Choose it only if you want a hands-on, keyboard-driven setup. Needs `services.xserver.enable` and appears as a session on your login screen.

```nix
services.xserver.windowManager.bspwm.enable = true;
```
