---
option: services.syncthing.group
related: services.syncthing.user, services.syncthing.dataDir
rank: 2
---

The Linux group the Syncthing service runs under. By default a group called `syncthing` is created. If you run Syncthing as your own user, set this to your own group (on NixOS usually `users`) so files it creates have matching ownership. Mismatched user and group settings can cause permission errors when Syncthing tries to write to synced folders.

```nix
services.syncthing.group = "users";
```
