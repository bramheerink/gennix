---
option: systemd.tmpfiles.rules
related: systemd.tmpfiles.settings, users.users, users.groups
rank: 19
---

Rules, one per line, that make sure certain files and directories exist with the right owner and permissions, or that old files are cleaned up. They are applied at boot and when you switch configurations, using the tmpfiles.d format, for example `d /srv/data 0755 alice users -`. Despite the name, the files do not have to be temporary. Left empty, only rules from NixOS modules apply. A wrong rule can delete files you wanted to keep, for example an age field on an important directory, or change permissions so a service can no longer read its data.

```nix
systemd.tmpfiles.rules = [ "d /srv/data 0755 alice users -" ];
```
