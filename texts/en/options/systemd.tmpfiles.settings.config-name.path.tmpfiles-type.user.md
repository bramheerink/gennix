---
option: systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.user
related: systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.group, systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.mode, users.users
rank: 9
---

The user that should own a file or directory created by a tmpfiles rule. You can give a user name like `alice` or a numeric user ID. Set it when a particular person or service account must own the path, for example a data directory for a program. Left at `-`, the user who runs systemd-tmpfiles is used, which at boot normally means root. A wrong owner can stop a service from writing its data or give a user control over files they should not have.

```nix
systemd.tmpfiles.settings."10-data"."/srv/data".d.user = "alice";
```
