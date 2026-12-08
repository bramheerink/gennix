---
option: systemd.user.services.<name>.description
related: systemd.user.services.<name>.serviceConfig, systemd.user.services.<name>.wantedBy
rank: 6
---

A short human-readable name for a user service, shown by `systemctl --user status` and in the journal. It only makes logs easier to read and does not change what the service does. Left empty, systemd shows the unit name instead. Set it to something like "Sync my notes folder" so you can spot it quickly. Changing it is harmless: a change in only the description does not cause the service to be restarted when you switch to the new configuration.

```nix
systemd.user.services.syncnotes.description = "Sync my notes folder";
```
