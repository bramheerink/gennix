---
option: services.syncthing.enable
related: services.syncthing.user, services.syncthing.dataDir, services.syncthing.openDefaultPorts, services.syncthing.settings.folders
rank: 7
---

Syncthing keeps folders in sync between your own devices, directly and encrypted, without a cloud provider in between. Enabling it runs Syncthing as a background service, by default under a separate `syncthing` user, with a web interface at `http://127.0.0.1:8384`. For syncing your personal files, set `services.syncthing.user` to your own username. To let other devices connect directly, also set `services.syncthing.openDefaultPorts`.

```nix
services.syncthing.enable = true;
```
