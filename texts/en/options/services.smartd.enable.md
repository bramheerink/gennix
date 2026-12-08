---
option: services.smartd.enable
related: services.smartd.notifications.mail.enable, services.smartd.notifications.x11.enable, services.smartd.autodetect
rank: 3
---

Runs smartd, which watches the built-in health reports (SMART data) of your hard drives and SSDs and warns you when a disk starts to fail, often before you lose data. By default it scans all disks automatically and shows warnings to logged-in terminal users; email or desktop notifications can be configured under `services.smartd.notifications`. It uses very little resources. Recommended on any machine whose data you care about, especially servers.

```nix
services.smartd.enable = true;
```
