---
option: services.postgresql.ensureUsers
related: services.postgresql.ensureDatabases, services.postgresql.enable
rank: 3
---

Database accounts that NixOS creates automatically. Each entry has a `name`, and you can set `ensureDBOwnership = true` to make the user own a database with the same name. These users log in without a password through peer authentication, which only works for the Linux user with the same name on this machine. Nothing is ever deleted or revoked when you remove an entry; cleanup is manual. Left empty, no extra users are created.

```nix
services.postgresql.ensureUsers = [ { name = "myapp"; ensureDBOwnership = true; } ];
```
