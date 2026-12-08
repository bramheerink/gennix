---
option: systemd.user.services.<name>.after
related: systemd.user.services.<name>.wantedBy, systemd.user.services.<name>.serviceConfig
rank: 4
---

Sets the start order for a user service: if any of the listed units are starting at the same time, this one waits until they are up. It does not start them by itself. A typical use is waiting for `graphical-session.target` before starting a program that needs the desktop. Left empty, the service may start in parallel with everything else in your session, which can make it fail if something it needs is not ready. Circular ordering between units can make systemd skip some of them.

```nix
systemd.user.services.syncnotes.after = [ "graphical-session.target" ];
```
