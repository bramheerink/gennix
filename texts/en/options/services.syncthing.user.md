---
option: services.syncthing.user
related: services.syncthing.group, services.syncthing.dataDir, services.syncthing.configDir
rank: 2
---

The Linux user account Syncthing runs as. By default NixOS creates a separate `syncthing` user whose home is `services.syncthing.dataDir`. On a personal desktop it is common to set this to your own username, so Syncthing can read and write your home folder and synced files belong to you. If you do, also set `dataDir` and `configDir` to paths inside your home. A user without access to the synced folders causes permission errors.

```nix
services.syncthing.user = "alice";
```
