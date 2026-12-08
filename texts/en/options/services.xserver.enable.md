---
option: services.xserver.enable
related: services.xserver.xkb.layout, services.xserver.videoDrivers, services.xserver.displayManager.lightdm.enable, services.libinput.enable
rank: 11
---

Turns on the X server (X11), the traditional Linux system for drawing windows on screen. Many desktop setups in NixOS still hang off this option, including the GNOME, KDE, Xfce and many window manager modules, even when they also support Wayland. Turn it on when you want a graphical desktop, together with a desktop environment or window manager and a display manager. Left off, you get only a text console unless you use a pure Wayland setup.

```nix
services.xserver.enable = true;
```
