---
option: services.postgresql.package
related: services.postgresql.enable, system.stateVersion
rank: 2
---

Which major version of PostgreSQL to run. The default depends on `system.stateVersion`: PostgreSQL 18 for new installs on 26.11, older versions for older installs, so existing databases keep working. Changing the major version is not a simple switch: the data must be migrated with an upgrade procedure first. Each major version uses its own data folder, such as `/var/lib/postgresql/18`, so switching without migrating starts an empty database and apps that use it lose sight of their data. Do not change it casually.

```nix
services.postgresql.package = pkgs.postgresql_18;
```
