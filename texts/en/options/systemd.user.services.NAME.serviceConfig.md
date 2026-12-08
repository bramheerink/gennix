---
option: systemd.user.services.<name>.serviceConfig
related: systemd.user.services.<name>.wantedBy, systemd.user.services.<name>.description, systemd.user.services
rank: 8
---

Detailed systemd settings for how a user service runs, such as the command to start (`ExecStart`), whether it restarts on failure and its type. Each key becomes a line in the `[Service]` section, using names from the systemd.service manual. You need it when you write a user service without the simpler `script` option. Left empty, systemd defaults apply. A wrong command or `Type` can make the service fail or keep restarting, though it only affects users' sessions, not the whole system.

```nix
systemd.user.services.syncnotes.serviceConfig.ExecStart = "${pkgs.rsync}/bin/rsync -a %h/notes/ /mnt/backup/notes/";
```
