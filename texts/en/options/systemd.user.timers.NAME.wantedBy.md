---
option: systemd.user.timers.<name>.wantedBy
related: systemd.user.timers.<name>.timerConfig, systemd.user.timers
rank: 2
---

Decides when a user timer is switched on. The usual value is `[ "timers.target" ]`, which activates the timer when a user session starts so its schedule begins. Without it, the timer is defined but never active, and the scheduled job never runs. Pointing it at a target that is never reached in the user session means the timer never starts.

```nix
systemd.user.timers.syncnotes.wantedBy = [ "timers.target" ];
```
