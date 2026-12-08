---
option: services.desktopManager.gnome.enable
related: services.displayManager.gdm.enable, services.desktopManager.plasma6.enable, environment.gnome.excludePackages
rank: 5
---

Installs the GNOME desktop: a complete, polished desktop environment with its own apps, settings and file manager. NixOS also sets up the services GNOME relies on. You normally pair it with the GDM login screen through `services.displayManager.gdm.enable`. Leave it off if you use another desktop. Installing more than one desktop on the same system can work but sometimes causes conflicts over themes or default apps.

```nix
services.desktopManager.gnome.enable = true;
```
