---
option: systemd.services.<name>.path
related: systemd.services.<name>.script, systemd.services.<name>.environment, systemd.services.<name>.preStart
rank: 5
---

Programs that the service should be able to find by name. Services do not see the packages you install system-wide automatically, so if your service script calls tools like `rsync` or `curl`, list their packages here. Both their `bin` and `sbin` directories are added to the service's PATH. Left empty, only a minimal set of basic tools is available, and commands in your script may fail with "command not found". Adding packages here only affects this service.

```nix
systemd.services.backup.path = [ pkgs.rsync pkgs.openssh ];
```
