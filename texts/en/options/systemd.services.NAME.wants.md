---
option: systemd.services.<name>.wants
related: systemd.services.<name>.after, systemd.services.<name>.requires, systemd.services.<name>.wantedBy
rank: 6
---

A soft dependency: starting this service also tries to start the listed units, but the service still runs if they fail. This is the gentle alternative to `requires`, and the most common way to pull in something like `network-online.target`. It does not set the order, so you usually list the same units in `after` too. Left empty, nothing extra is started along with the service. Listing heavy units here can start more on your system than you expected.

```nix
systemd.services.backup.wants = [ "network-online.target" ];
```
