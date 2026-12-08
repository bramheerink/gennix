---
option: systemd.user.targets.<name>.description
related: systemd.user.targets.<name>.wants, systemd.user.targets.<name>.after
rank: 3
---

A short human-readable name for a user target, shown by `systemctl --user` and in logs. It only helps you recognize the target and does not change its behavior. Left empty, systemd shows the unit name instead. Set it to something that explains what the group of services is for, such as "Sway compositor session". Changing it is harmless and does not affect which services start.

```nix
systemd.user.targets.sway-session.description = "Sway compositor session";
```
