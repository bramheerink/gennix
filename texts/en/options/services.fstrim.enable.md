---
option: services.fstrim.enable
related: services.fstrim.interval
rank: 5
---

Runs TRIM on your drives once a week in the background. TRIM tells an SSD which blocks are no longer in use, which keeps it fast and helps it last longer. It is on by default and safe to leave on, even on hard disks, where it simply does nothing. The schedule can be changed with `services.fstrim.interval`. Turning it off can slowly reduce SSD write performance over time.

```nix
services.fstrim.enable = true;
```
