---
option: services.displayManager.gdm.enable
related: services.desktopManager.gnome.enable, services.displayManager.sddm.enable, services.displayManager.defaultSession
rank: 5
---

Uses GDM, the GNOME login screen, as the graphical screen where you pick a user and type your password after booting. It is the usual choice together with the GNOME desktop, but it can start other desktops too. Leave it off if you use a different login screen, such as SDDM; only enable one. Without any login screen, the machine boots to a text console and you start your desktop by hand.

```nix
services.displayManager.gdm.enable = true;
```
