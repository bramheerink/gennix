---
option: services.udev.extraRules
related: services.udev.packages, users.users.<name>.extraGroups
rank: 8
---

Your own udev rules, written to a file that is applied after all other rules. udev reacts when hardware appears, and rules can change device permissions, names or trigger actions, for example letting normal users access a USB programming device or a game controller. Left empty, only the standard rules apply. A wrong rule can make devices unusable, rename network interfaces, or in bad cases interfere with disks needed at boot. Many devices also have ready-made rule packages via `services.udev.packages`.

```nix
services.udev.extraRules = ''SUBSYSTEM=="usb", ATTR{idVendor}=="2341", MODE="0666"'';
```
