---
option: systemd.services.<name>.description
related: systemd.services.<name>.script, systemd.services.<name>.wantedBy, systemd.services.<name>.serviceConfig
rank: 14
---

A short human-readable name for the service, shown in boot messages and in the output of `systemctl status` and the journal. It has no effect on how the service works; it only makes logs easier to read. Set it to something like "Nightly backup" so you can recognize the service quickly. Left empty, systemd shows the unit name instead. Changing it is harmless: when you switch to the new configuration, a change in only the description does not restart the service.

```nix
systemd.services.backup.description = "Nightly backup of home directories";
```
