---
option: xdg.autostart.enable
related: xdg.portal.enable
rank: 2
---

Lets programs start automatically when you log in, using the standard autostart entries many apps install, such as chat clients or cloud sync tools. On desktops without their own autostart handling, systemd takes care of starting these entries. Leave it on unless you want no programs to start on their own at login. Turning it off only stops that systemd-based autostart; desktops such as GNOME or KDE that handle autostart themselves may still start them.

```nix
xdg.autostart.enable = false;
```
