---
option: services.tlp.enable
related: services.tlp.settings, services.power-profiles-daemon.enable, services.thermald.enable
rank: 6
---

TLP is a power management tool for laptops that applies many battery-saving tweaks automatically when on battery, and switches back to performance on AC power. It can also set battery charge limits on supported laptops via `services.tlp.settings`. It conflicts with `services.power-profiles-daemon.enable`, which GNOME and KDE enable by default; the build fails if both are on, so turn that one off when using TLP. Mainly useful on laptops.

```nix
services.tlp.enable = true;
```
