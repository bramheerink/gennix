---
option: services.picom.enable
related: services.picom.settings, services.picom.backend, services.picom.vSync, services.xserver.windowManager.bspwm.enable
rank: 2
---

Picom is a compositor for X11 desktops. It adds visual effects that plain window managers lack: transparency, shadows, fading, and smoother screen updates without tearing. It is mostly used with lightweight window managers such as i3, bspwm or Openbox; full desktops like GNOME and KDE have their own compositor and do not need it. It does nothing on Wayland. Leave it off if you see no tearing and do not want effects.

```nix
services.picom.enable = true;
```
