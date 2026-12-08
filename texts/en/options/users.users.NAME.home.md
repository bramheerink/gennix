---
option: users.users.<name>.home
related: users.users.<name>.isNormalUser, users.users.<name>.createHome
rank: 9
---

The user's home directory, where their personal files and settings live. For normal users (`isNormalUser = true`) NixOS sets this to `/home/<username>` and creates it automatically, so you rarely need to change it. For system users the default is `/var/empty`, meaning no real home. Change it only when you want the home somewhere else, for example on another disk. Moving it after the user already has files will not copy those files, so the user may appear to start from scratch.

```nix
users.users.alice.home = "/data/home/alice";
```
