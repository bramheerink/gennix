---
option: systemd.settings.Manager
related: systemd.services, systemd.suppressedSystemUnits
rank: 2
---

Global settings for systemd itself, the program that starts and stops all services on your machine. Each key becomes a line in `/etc/systemd/system.conf`, using names from the systemd-system.conf manual. A common change is shortening `DefaultTimeoutStopSec` so shutdown does not hang for 90 seconds on a stuck service. By default NixOS only turns on IO and IP accounting. Because these settings affect every service and the boot itself, a wrong value, such as a watchdog or very short timeout, can make boot or shutdown fail or behave strangely.

```nix
systemd.settings.Manager.DefaultTimeoutStopSec = "10s";
```
