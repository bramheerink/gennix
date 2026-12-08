---
option: xdg.portal.enable
related: xdg.portal.extraPortals, xdg.portal.config, services.flatpak.enable
rank: 7
---

Turns on desktop portals: helper services that let apps, especially sandboxed ones like Flatpak, open file pickers, share your screen, open links and more. Full desktops like GNOME and KDE enable this for you. On a plain window manager you usually turn it on yourself. You must also list at least one portal implementation in `xdg.portal.extraPortals`, otherwise the configuration will not build. Left off on a minimal setup, file dialogs, screen sharing and Flatpak integration may not work.

```nix
xdg.portal.enable = true;
```
