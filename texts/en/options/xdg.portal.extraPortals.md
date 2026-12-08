---
option: xdg.portal.extraPortals
related: xdg.portal.enable, xdg.portal.config
rank: 3
---

The portal programs that actually show file pickers, screen sharing dialogs and similar when apps ask for them. At least one is required when portals are enabled. GNOME and KDE add their own automatically; on other desktops you choose one, for example `pkgs.xdg-desktop-portal-gtk` for a general GTK file picker, or `pkgs.xdg-desktop-portal-wlr` for screen sharing on wlroots-based compositors like Sway. Left empty with portals on, the configuration fails to build.

```nix
xdg.portal.extraPortals = [ pkgs.xdg-desktop-portal-gtk ];
```
