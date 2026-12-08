---
option: systemd.timers.<name>.timerConfig
related: systemd.timers.<name>.wantedBy, systemd.services.<name>.script, systemd.timers.<name>.description
rank: 7
---

Says when a timer fires, the systemd replacement for cron jobs. Keys such as `OnCalendar` (for example `daily` or `Mon *-*-* 03:00`), `OnBootSec` and `Persistent` become lines in the `[Timer]` section. By default a timer starts the service with the same name, so `systemd.timers.backup` runs `systemd.services.backup`. Left empty, the timer has no schedule and never fires. A wrong schedule simply runs your job too often, too rarely or not at all, so check it with `systemctl list-timers`.

```nix
systemd.timers.backup.timerConfig.OnCalendar = "daily";
```
