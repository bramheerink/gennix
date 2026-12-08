---
option: services.postgresql.ensureDatabases
related: services.postgresql.ensureUsers, services.postgresql.enable
rank: 3
---

Names of databases that NixOS creates automatically if they do not exist yet. It never deletes anything: removing a name from this list leaves the database in place, so you must drop old ones by hand. Typically paired with `ensureUsers` so an app's user owns its database, by giving the user and the database the same name. Left empty, no databases are created automatically.

```nix
services.postgresql.ensureDatabases = [ "myapp" ];
```
