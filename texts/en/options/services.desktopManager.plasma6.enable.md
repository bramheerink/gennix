---
option: services.desktopManager.plasma6.enable
related: services.displayManager.sddm.enable, services.desktopManager.gnome.enable, programs.kdeconnect.enable
rank: 7
---

Installs KDE Plasma 6, a full desktop environment that looks familiar to Windows users and is highly customizable, along with the KDE base apps. You normally pair it with the SDDM login screen through `services.displayManager.sddm.enable`. Leave it off if you use another desktop. Installing Plasma and GNOME together can work but sometimes causes conflicts over themes or default apps.

```nix
services.desktopManager.plasma6.enable = true;
```
