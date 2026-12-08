---
option: systemd.services.<name>.wantedBy
related: systemd.services.<name>.after, systemd.services.<name>.wants, systemd.services.<name>.script
rank: 7
---

Decides when the service is started automatically. The usual value is `[ "multi-user.target" ]`, which means start the service on every normal boot. Without this, a service you define just sits there until something else starts it or you run `systemctl start` yourself. Leave it empty for services that only a timer or another service should trigger. Adding a slow or hanging service to a boot target can delay startup, and pointing it at a target that is never reached means it never starts.

```nix
systemd.services.myapp.wantedBy = [ "multi-user.target" ];
```
