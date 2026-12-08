---
option: services.postgresqlBackup.startAt
related: services.postgresqlBackup.enable, services.postgresqlBackup.compression
rank: 2
---

When the PostgreSQL backups run, written in systemd's calendar format. The default `*-*-* 01:15:00` means every day at 01:15. You can use simple words like `daily` or `weekly`, a time like `03:00`, or a list of several times. If the machine is usually switched off at night, pick a time when it is on, otherwise backups will not run. Check upcoming runs with `systemctl list-timers`.

```nix
services.postgresqlBackup.startAt = "*-*-* 03:30:00";
```
