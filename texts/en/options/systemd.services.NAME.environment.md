---
option: systemd.services.<name>.environment
related: systemd.services.<name>.path, systemd.services.<name>.serviceConfig, systemd.services.<name>.script
rank: 4
---

Environment variables that the service's programs see when they run, such as a config path, a language setting or a proxy address. Each name you list becomes a variable with the given value. Use it when a program reads its settings from environment variables. Left empty, the service gets only the standard variables systemd and NixOS provide. Do not put passwords or tokens here: the values end up in the world-readable Nix store. A wrong value can make the service fail to start or behave differently than expected.

```nix
systemd.services.myapp.environment.LOG_LEVEL = "debug";
```
