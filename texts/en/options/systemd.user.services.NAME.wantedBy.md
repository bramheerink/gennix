---
option: systemd.user.services.<name>.wantedBy
related: systemd.user.services.<name>.after, systemd.user.services.<name>.serviceConfig, systemd.user.services
rank: 4
---

Decides when a user service starts automatically. The usual value is `[ "default.target" ]`, which starts it whenever a user logs in, or `[ "graphical-session.target" ]` for things that need the desktop. Without this, the service is defined but only runs if you start it with `systemctl --user start`. Pointing it at a target that is never reached in your session means it never starts.

```nix
systemd.user.services.syncnotes.wantedBy = [ "default.target" ];
```
