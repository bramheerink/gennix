---
option: systemd.timers.<name>.wantedBy
related: systemd.timers.<name>.timerConfig, systemd.services.<name>.script
rank: 6
---

Decides when the timer itself is switched on. For a timer, the usual value is `[ "timers.target" ]`, which activates it on every boot so its schedule starts counting. Without this, the timer is defined but never active, and your scheduled job never runs. Leave it empty only if something else should activate the timer. Pointing it at a target that is never reached means the schedule is never started.

```nix
systemd.timers.backup.wantedBy = [ "timers.target" ];
```
