---
option: services.blueman.enable
related: hardware.bluetooth.enable
rank: 7
---

Installs Blueman, a graphical Bluetooth manager with a tray icon for pairing and connecting headphones, mice and other devices. It is mainly useful with window managers like Sway or Hyprland, since GNOME and Plasma have their own Bluetooth settings. Blueman is only the interface; Bluetooth itself must be turned on with `hardware.bluetooth.enable`, otherwise it has nothing to manage.

```nix
services.blueman.enable = true;
```
