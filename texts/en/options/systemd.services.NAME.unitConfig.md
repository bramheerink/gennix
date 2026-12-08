---
option: systemd.services.<name>.unitConfig
related: systemd.services.<name>.serviceConfig, systemd.services.<name>.after, systemd.services.<name>.description
rank: 24
---

General systemd settings for the service that are not specific to how it runs, such as conditions (only start if a file exists), documentation links or failure actions. Each key becomes a line in the `[Unit]` section, using names from the systemd.unit manual. Many common entries, such as dependencies and the description, have their own NixOS options, so use those where possible. Left empty, only what NixOS and the other options generate is used. A wrong condition can make the service silently never start.

```nix
systemd.services.myapp.unitConfig.ConditionPathExists = "/etc/myapp/config.toml";
```
