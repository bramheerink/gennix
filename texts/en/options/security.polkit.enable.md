---
option: security.polkit.enable
related: security.rtkit.enable, security.sudo.enable, security.run0.enable
rank: 6
---

Polkit is the service that decides whether a normal user may do privileged things from desktop apps, such as mounting a USB drive, shutting down, changing network settings or installing firmware, and shows a password prompt when needed. Desktops like GNOME and Plasma turn it on for you, as do Flatpak, GameMode and others. Turning it off when your desktop needs it breaks those actions; they will be refused or silently fail.

```nix
security.polkit.enable = true;
```
