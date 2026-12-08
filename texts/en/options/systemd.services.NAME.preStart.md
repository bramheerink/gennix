---
option: systemd.services.<name>.preStart
related: systemd.services.<name>.script, systemd.services.<name>.path, systemd.services.<name>.serviceConfig
rank: 5
---

Shell commands that run before the service's main program starts, for example to create a directory, generate a config file or wait for something. NixOS wraps them into a script that systemd runs as a pre-start step. If any command fails, the service does not start. Left empty, nothing extra runs before the main program. A command that hangs will keep the service, and possibly boot, waiting until systemd's start timeout runs out.

```nix
systemd.services.myapp.preStart = "mkdir -p /var/lib/myapp/cache";
```
