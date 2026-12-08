---
option: systemd.services.<name>.requires
related: systemd.services.<name>.after, systemd.services.<name>.wants, systemd.services.<name>.bindsTo
rank: 5
---

A hard dependency: starting this service also starts the listed units, and if they are stopped or fail, this service is stopped too. Use it when your service really cannot work without another one, such as a database. It does not set the start order, so you usually add the same units to `after`. Left empty, the service does not depend on anything. Requiring a unit that often fails or does not exist will keep your service from running.

```nix
systemd.services.myapp.requires = [ "postgresql.service" ];
```
