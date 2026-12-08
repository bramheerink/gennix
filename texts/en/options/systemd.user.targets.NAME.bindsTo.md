---
option: systemd.user.targets.<name>.bindsTo
related: systemd.user.targets.<name>.wants, systemd.user.targets.<name>.after
rank: 3
---

A strong dependency for a user target: starting the target also starts the listed units, and if any of them stops, the target stops too. It is often used to tie a custom session target to `graphical-session.target`, so everything attached to it stops when you log out of the desktop. Left empty, no such tie exists. Binding to the wrong unit can make your target, and the services attached to it, stop unexpectedly.

```nix
systemd.user.targets.sway-session.bindsTo = [ "graphical-session.target" ];
```
