---
option: services.flatpak.enable
related: xdg.portal.enable, programs.appimage.enable
rank: 6
---

Enables Flatpak, a way to install desktop apps from app stores like Flathub, packaged separately from the rest of the system. It is handy for apps not in NixOS, or when you want the developer's own build. NixOS requires `xdg.portal.enable` to be on, or the rebuild stops with an error. After enabling, add Flathub yourself with `flatpak remote-add`. Flatpak apps are not managed by your NixOS configuration and update separately.

```nix
services.flatpak.enable = true;
```
