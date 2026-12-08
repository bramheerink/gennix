---
option: systemd.user.services
related: systemd.user.services.<name>.wantedBy, systemd.user.services.<name>.serviceConfig, systemd.user.timers, systemd.services
rank: 10
---

Background services that run inside a user's own session instead of as system services. They start when the user logs in, run with that user's permissions, and are managed with `systemctl --user`. This is a good fit for things like a sync tool or a personal script that should only run while you are logged in. Definitions here apply to every user on the machine. Left empty, only user services from NixOS modules or installed packages exist. A broken user service mostly affects that user's session rather than the whole system.

```nix
systemd.user.services.syncnotes.script = "rsync -a ~/notes/ /mnt/backup/notes/";
```
