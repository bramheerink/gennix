---
option: services.immich.mediaLocation
related: services.immich.enable, fileSystems.<name>.mountPoint
rank: 2
---

The folder where Immich stores the uploaded photos and videos. The default is `/var/lib/immich`, which lives on your system disk. Change it if your photo collection should live on a larger disk, for example a separate data drive. If you pick a different folder, you must create it yourself and make sure the `immich` user can read and write it, otherwise uploads will fail. Moving the location later does not move existing files for you.

```nix
services.immich.mediaLocation = "/mnt/data/immich";
```
