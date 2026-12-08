---
option: systemd.services.<name>.script
related: systemd.services.<name>.path, systemd.services.<name>.serviceConfig, systemd.services.<name>.wantedBy, systemd.services.<name>.preStart
rank: 8
---

The shell commands that make up the service's main job. NixOS wraps them into a script and runs it as the service, which is the easiest way to run your own commands from systemd without writing a unit file by hand. Programs the script uses must be listed in `path`, because the service does not see your installed packages. Left empty, you must set the program yourself through `serviceConfig.ExecStart`. A script that hangs, or loops forever when it should exit, can block other units that wait for it.

```nix
systemd.services.backup.script = "rsync -a /home/alice/ /mnt/backup/alice/";
```
