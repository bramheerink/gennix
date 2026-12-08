---
option: systemd.user.targets.<name>.after
related: systemd.user.targets.<name>.wants, systemd.user.targets.<name>.bindsTo, systemd.user.targets.<name>.description
rank: 3
---

Sets the start order for a user target, a named group of user services that start together. If any of the listed units are starting at the same time, the target waits until they are up. It does not start them by itself; combine it with `wants` for that. Left empty, no ordering is added. Targets are an advanced feature, mostly useful when you build your own session setup, for example for a window manager without a full desktop. Circular ordering can make systemd skip units.

```nix
systemd.user.targets.sway-session.after = [ "graphical-session-pre.target" ];
```
