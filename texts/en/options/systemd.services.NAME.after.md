---
option: systemd.services.<name>.after
related: systemd.services.<name>.wants, systemd.services.<name>.requires, systemd.services.<name>.wantedBy
rank: 26
---

Sets the start order for a service: if any of the listed units are starting at the same time, this service waits until they are up. It does not start those units by itself; combine it with `wants` or `requires` for that. A common use is waiting for the network with `network-online.target`. Left empty, systemd may start the service in parallel with everything else, which can make it fail if it needs something that is not ready yet. Creating circular ordering between units can make systemd drop jobs during boot.

```nix
systemd.services.backup.after = [ "network-online.target" ];
```
