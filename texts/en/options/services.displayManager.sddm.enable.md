---
option: services.displayManager.sddm.enable
related: services.desktopManager.plasma6.enable, services.displayManager.gdm.enable, services.displayManager.defaultSession
rank: 7
---

Uses SDDM as the graphical login screen, where you choose a user and type your password after booting. It is the usual choice for KDE Plasma and also works well with Hyprland, Sway and others. Leave it off if you use a different login screen, such as GDM; only enable one. Without any login screen, the machine boots to a text console and you start your desktop by hand.

```nix
services.displayManager.sddm.enable = true;
```
