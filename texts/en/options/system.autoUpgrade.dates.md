---
option: system.autoUpgrade.dates
related: system.autoUpgrade.enable, system.autoUpgrade.randomizedDelaySec, system.autoUpgrade.persistent
rank: 5
---

When automatic upgrades run, in systemd's calendar format. The default `04:40` runs once a day at 4:40 in the morning. You can write `daily`, `weekly`, or a specific time like `Sun 03:00`. If the machine is off at that time, the upgrade runs soon after the next boot instead, because `system.autoUpgrade.persistent` is on by default; turn that off if you do not want catch-up runs. Only matters when `system.autoUpgrade.enable` is on.

```nix
system.autoUpgrade.dates = "weekly";
```
