---
option: services.power-profiles-daemon.enable
related: services.tlp.enable, services.upower.enable, services.thermald.enable
rank: 6
---

A background service that lets you switch between power modes, such as power saver, balanced and performance, usually from your desktop's battery or quick settings menu. GNOME and KDE use it for their power mode switch. Good for laptops that should save battery or desktops that should run at full speed. It cannot be combined with `services.tlp.enable` or auto-cpufreq; the build fails if both are on. Left off, the desktop's power mode switch may be missing.

```nix
services.power-profiles-daemon.enable = true;
```
