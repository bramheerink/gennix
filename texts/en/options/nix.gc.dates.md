---
option: nix.gc.dates
related: nix.gc.automatic, nix.gc.options
rank: 8
---

When the automatic cleanup from `nix.gc.automatic` runs. The value uses systemd's calendar format, so simple words like `daily` or `weekly` work, as do times such as `03:15` or `Sun 04:00`. The default is every day at 03:15; for most desktops and servers once a week is plenty. If your computer is usually off at night, pick a time it is actually on. This setting does nothing unless `nix.gc.automatic` is turned on.

```nix
nix.gc.dates = "weekly";
```
