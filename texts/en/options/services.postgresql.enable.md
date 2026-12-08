---
option: services.postgresql.enable
related: services.postgresql.ensureDatabases, services.postgresql.ensureUsers, services.postgresql.package, services.postgresqlBackup.enable
rank: 4
---

Runs PostgreSQL, a popular and reliable database server. Many self-hosted apps (Nextcloud, Immich, Gitea and others) store their data in it, and their NixOS modules often turn it on for you. Enable it yourself when you want a database for your own projects. Data lives in `/var/lib/postgresql`. Use `ensureDatabases` and `ensureUsers` to create databases and accounts declaratively. It only listens locally by default.

```nix
services.postgresql.enable = true;
```
