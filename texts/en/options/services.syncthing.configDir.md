---
option: services.syncthing.configDir
related: services.syncthing.dataDir, services.syncthing.user
rank: 2
---

The folder where Syncthing keeps its own settings, its device identity keys and its database. By default it is `.config/syncthing` inside `services.syncthing.dataDir`, so with the default user that is `/var/lib/syncthing/.config/syncthing`. Change it only if you want Syncthing's state somewhere else, for example when running it as your own user. Moving it without copying the old contents gives Syncthing a new device ID, and your other devices will see it as a stranger.

```nix
services.syncthing.configDir = "/home/alice/.config/syncthing";
```
