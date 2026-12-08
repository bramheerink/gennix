---
option: services.displayManager.defaultSession
related: services.displayManager.autoLogin.enable, services.displayManager.sddm.enable, services.displayManager.gdm.enable
rank: 2
---

Which desktop session the login screen selects by default, such as `plasma`, `gnome`, `hyprland` or `sway`. It matters when more than one desktop is installed, and it is also the session used for automatic login. Left empty, the login screen uses its own default. Only works with the GDM, LightDM and SDDM login screens. If you are unsure of the exact names, set it to an empty string; the rebuild then fails with an error listing the available sessions.

```nix
services.displayManager.defaultSession = "plasma";
```
