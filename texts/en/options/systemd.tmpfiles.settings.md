---
option: systemd.tmpfiles.settings
related: systemd.tmpfiles.rules, systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.mode, systemd.tmpfiles.settings.<config-name>.<path>.<tmpfiles-type>.user
rank: 5
---

A structured way to write the same rules as `systemd.tmpfiles.rules`: making sure files and directories exist with a given owner and permissions, or cleaning them up. Instead of one line of text per rule, you name a rule file, then the path, then the type (such as `d` for directory) with fields like user, group and mode. It is easier to read and to change from several places. Left empty, nothing is added. As with the text rules, a mistake can delete data or change permissions so a service stops working.

```nix
systemd.tmpfiles.settings."10-data"."/srv/data".d = { user = "alice"; group = "users"; mode = "0755"; };
```
