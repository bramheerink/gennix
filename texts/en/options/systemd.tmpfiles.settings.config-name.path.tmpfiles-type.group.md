---
option: systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.group
related: systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.user, systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.mode, users.groups
rank: 9
---

The group that should own a file or directory created by a tmpfiles rule. You can give a group name like `users` or a numeric group ID. Set it when people or a service in a particular group need access to the path. Left at `-`, the group of whoever runs systemd-tmpfiles is used, which at boot normally means root. A wrong group can lock a service or users out of their files, or give access to people who should not have it.

```nix
systemd.tmpfiles.settings."10-data"."/srv/data".d.group = "users";
```
