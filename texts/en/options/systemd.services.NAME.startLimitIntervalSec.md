---
option: systemd.services.<name>.startLimitIntervalSec
related: systemd.services.<name>.startLimitBurst, systemd.services.<name>.serviceConfig
rank: 2
---

Part of systemd's protection against services that crash and restart in a loop. Within this time window (in seconds), the service may only be started a limited number of times, set by `startLimitBurst`; after that systemd gives up and marks it failed. Increase it to be stricter, or set it to `0` to turn off the limit, for example for a service that should keep retrying forever. Left unset, systemd's built-in default applies. Turning the limit off for a crashing service can make it restart endlessly and fill your logs.

```nix
systemd.services.myapp.startLimitIntervalSec = 60;
```
