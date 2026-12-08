---
option: services.displayManager.sessionPackages
related: services.displayManager.defaultSession, services.displayManager.sddm.enable
rank: 4
---

Packages that add extra sessions to the login screen's session menu, for example a desktop or window manager that NixOS does not set up with its own option. Most desktops and window managers enabled through their own NixOS option, such as Hyprland or Plasma, add themselves here automatically, so you rarely need to touch this. Left empty, the login screen only shows the sessions those options provide.

```nix
services.displayManager.sessionPackages = [ pkgs.weston ];
```
