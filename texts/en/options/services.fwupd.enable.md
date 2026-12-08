---
option: services.fwupd.enable
rank: 6
---

Runs fwupd, the service that updates firmware on your laptop, docking station, SSD, mouse and other devices from the Linux Vendor Firmware Service. With it, desktop software centers such as GNOME Software or KDE Discover can offer firmware updates, or you can use `fwupdmgr refresh` and `fwupdmgr update` in the terminal. Only devices whose vendor publishes firmware there are supported. Leave it off if you prefer updating firmware another way.

```nix
services.fwupd.enable = true;
```
