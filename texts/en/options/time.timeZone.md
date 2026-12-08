---
option: time.timeZone
related: i18n.defaultLocale, services.timesyncd.enable, services.automatic-timezoned.enable
rank: 18
---

The time zone your clock shows, for example `Europe/Amsterdam` or `America/New_York`. Names come from the standard tz database list. Set it so times in your desktop, logs and scheduled jobs match where you live. Left at `null`, the system uses UTC, but you can then change the zone later with `timedatectl` without editing your configuration. Setting it here makes the zone fixed, and `timedatectl` can no longer change it.

```nix
time.timeZone = "Europe/Amsterdam";
```
