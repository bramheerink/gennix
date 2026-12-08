---
option: services.syncthing.dataDir
related: services.syncthing.user, services.syncthing.configDir, services.syncthing.settings.folders
rank: 2
---

The default base folder for Syncthing, and the home folder of the `syncthing` user if NixOS creates it. The default is `/var/lib/syncthing`. Many desktop users run Syncthing as their own account instead, setting `services.syncthing.user` to their username and this option to their home folder, so synced files are easy to reach and have the right owner. Individual synced folders can still live elsewhere via `services.syncthing.settings.folders`.

```nix
services.syncthing.dataDir = "/home/alice";
```
