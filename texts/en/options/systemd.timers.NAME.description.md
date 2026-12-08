---
option: systemd.timers.<name>.description
related: systemd.timers.<name>.timerConfig, systemd.timers.<name>.wantedBy, systemd.services
rank: 4
---

A short human-readable name for a timer, shown in `systemctl list-timers`, boot messages and logs. It does not change when or what the timer runs; it only helps you recognize it. Set it to something like "Run backup every night". Left empty, systemd shows the unit name instead. Changing it is harmless. Timers usually share their name with the service they trigger, so `systemd.timers.backup` starts `systemd.services.backup`.

```nix
systemd.timers.backup.description = "Run backup every night";
```
