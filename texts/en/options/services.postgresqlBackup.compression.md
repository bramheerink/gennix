---
option: services.postgresqlBackup.compression
related: services.postgresqlBackup.enable, services.postgresqlBackup.location
rank: 2
---

How the database backup files made by `services.postgresqlBackup` are compressed. The default `gzip` is widely supported and makes backups much smaller. `zstd` is usually faster and compresses better. `none` keeps plain SQL files, which are larger but can be read directly. Changing it only affects new backups; older files keep their format. Pick what your restore tools can handle.

```nix
services.postgresqlBackup.compression = "zstd";
```
