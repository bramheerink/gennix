---
option: systemd.user.timers
related: systemd.user.timers.<name>.timerConfig, systemd.user.timers.<name>.wantedBy, systemd.user.services, systemd.timers.<name>.timerConfig
rank: 2
---

Scheduled jobs that run inside a user's session, the per-user version of systemd timers (a modern replacement for cron). Each timer normally starts the user service with the same name, with the permissions of the logged-in user. Definitions apply to every user. Use this for things like a personal backup or reminder that should run while you are logged in. Left empty, only user timers from modules or packages exist. User timers usually only run while the user has a session, unless lingering is enabled for that user.

```nix
systemd.user.timers.syncnotes.timerConfig.OnCalendar = "hourly";
```
