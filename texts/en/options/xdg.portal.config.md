---
option: xdg.portal.config
related: xdg.portal.enable, xdg.portal.extraPortals
rank: 2
---

Chooses which portal program handles which task when more than one is installed. Portals are the helpers that show file pickers, screen sharing dialogs and similar for sandboxed apps like Flatpak. You set a default per desktop, or under `common` for all desktops, for example `gtk` or `*`. Mostly needed on window managers such as Sway or Hyprland that mix several portals. Left empty, the portal service follows the settings shipped by the portal packages. A wrong choice can make file pickers or screen sharing stop working.

```nix
xdg.portal.config.common.default = "*";
```
