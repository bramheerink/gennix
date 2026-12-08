---
option: services.xserver.displayManager.lightdm.enable
related: services.xserver.enable, services.xserver.displayManager.lightdm.greeters.slick.enable, services.xserver.displayManager.lightdm.background, services.displayManager.autoLogin.enable
rank: 3
---

LightDM is a lightweight login screen (display manager): the graphical screen where you pick your user, type your password and choose a desktop session. It is a common choice with Xfce, Cinnamon, MATE and window managers. It is not needed if you use GNOME's GDM or KDE's SDDM; enable only one display manager. Requires `services.xserver.enable`. When the X server is on and no other display manager is chosen, NixOS turns LightDM on automatically, so you rarely need to set this yourself.

```nix
services.xserver.displayManager.lightdm.enable = true;
```
