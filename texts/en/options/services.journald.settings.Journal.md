---
option: services.journald.settings.Journal
related: services.logind.settings.Login
rank: 7
---

Settings for the system log (the journal), which records messages from services and the kernel; you read it with `journalctl`. Each key matches an entry in the `[Journal]` section of journald.conf, for example `SystemMaxUse` to cap how much disk space logs may use, or `MaxRetentionSec` to delete old entries after a while. Left empty, systemd's defaults apply, which limit the journal to a share of the disk. Change it if logs take too much space or you want them kept longer.

```nix
services.journald.settings.Journal.SystemMaxUse = "500M";
```
