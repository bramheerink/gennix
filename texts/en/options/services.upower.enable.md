---
option: services.upower.enable
related: services.power-profiles-daemon.enable, services.logind.settings.Login
rank: 2
---

UPower is a background service that tells desktop programs about power: battery level, whether you are on AC power, and the charge of wireless mice or keyboards. Battery indicators in panels and status bars depend on it, and desktop environments use it to act on low battery. GNOME and KDE turn it on themselves. On a minimal window manager setup, enable it if you want a working battery indicator. Left off, programs cannot read battery status.

```nix
services.upower.enable = true;
```
