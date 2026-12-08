---
option: services.postgresqlBackup.enable
related: services.postgresqlBackup.startAt, services.postgresqlBackup.location, services.postgresqlBackup.databases, services.postgresql.enable
rank: 3
---

Makes regular backup copies (dumps) of your PostgreSQL databases as files on disk. By default it dumps all databases once a day at 01:15 into `/var/backup/postgresql`, compressed with gzip. You can limit it to specific databases with `services.postgresqlBackup.databases`. These files sit on the same machine, so copy them elsewhere too if you want protection against disk failure. Leave it off only if you back up the database another way.

```nix
services.postgresqlBackup.enable = true;
```
