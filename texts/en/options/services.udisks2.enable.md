---
option: services.udisks2.enable
related: services.gvfs.enable, services.upower.enable
rank: 5
---

udisks2 is the background service that desktop programs use to see disks and mount USB sticks or external drives without needing root, for example by clicking a drive in the file manager. Full desktops like GNOME and KDE turn it on automatically, and so does `services.gvfs.enable`. On a minimal setup, enable it if you want drives to be mountable from a file manager or tools like `udiskie`. Left off, you have to mount drives manually with `sudo mount`.

```nix
services.udisks2.enable = true;
```
