---
option: systemd.user.timers.<name>.timerConfig
related: systemd.user.timers.<name>.wantedBy, systemd.user.services.<name>.serviceConfig, systemd.user.timers
rank: 2
---

Says when a user timer fires. Keys such as `OnCalendar` (for example `hourly` or `daily`), `OnBootSec` and `Persistent` become lines in the `[Timer]` section, using names from the systemd.timer manual. The timer starts the user service with the same name. Left empty, the timer has no schedule and never fires. A wrong schedule makes the job run too often, too rarely or never; check it with `systemctl --user list-timers`.

```nix
systemd.user.timers.syncnotes.timerConfig.OnCalendar = "hourly";
```
