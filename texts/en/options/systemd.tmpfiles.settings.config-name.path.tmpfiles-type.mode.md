---
option: systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.mode
related: systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.user, systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.group, systemd.tmpfiles.rules
rank: 10
---

The permissions for a file or directory created by a tmpfiles rule, written as an octal number like `0755` (everyone can read, only the owner can write) or `0700` (only the owner). Set it when a directory needs to be private or shared. Left at `-`, systemd-tmpfiles uses its own default for the type of entry. A too open mode can expose private data to other users, and a too strict one can stop a service from reading or writing the path.

```nix
systemd.tmpfiles.settings."10-data"."/srv/data".d.mode = "0750";
```
