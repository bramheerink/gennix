---
option: systemd.user.targets.<name>.wants
related: systemd.user.targets.<name>.bindsTo, systemd.user.targets.<name>.after, systemd.user.services.<name>.wantedBy
rank: 3
---

A soft dependency for a user target: when the target starts, systemd also tries to start the listed units, but continues if they fail. This is a common way to group several user services so they all start together with your session. Left empty, the target pulls in nothing extra, apart from units that name it in their own `wantedBy`. Listing heavy units here starts more in your session than you might expect.

```nix
systemd.user.targets.sway-session.wants = [ "graphical-session-pre.target" ];
```
