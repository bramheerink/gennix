---
option: systemd.services.<name>.bindsTo
related: systemd.services.<name>.requires, systemd.services.<name>.after, systemd.services.<name>.wants
rank: 11
---

A strong dependency: when this service starts, the listed units are started too, and if any of them stops or disappears, this service is stopped as well. It is stricter than `requires`. It is typically used to tie a service to a device or mount, so it stops when a disk is unplugged. Usually combined with `after` so the order is right. Left empty, no such tie exists. Binding to the wrong unit can make your service stop unexpectedly or never stay running.

```nix
systemd.services.backup.bindsTo = [ "mnt-backup.mount" ];
```
