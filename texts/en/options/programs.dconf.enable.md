---
option: programs.dconf.enable
related: programs.dconf.profiles, services.desktopManager.gnome.enable
rank: 11
---

dconf is the settings database used by GNOME and many GTK apps to store preferences like themes, fonts and app options. Enabling this makes it available system-wide. GNOME and Plasma turn it on for you, and so do Wayland compositors set up through their NixOS option, such as `programs.sway.enable` or `programs.hyprland.enable`. If you use an X11 window manager such as i3 and GTK apps complain that settings are not saved, or themes do not apply, you probably need this. Leaving it off is fine if you have no such problems.

```nix
programs.dconf.enable = true;
```
