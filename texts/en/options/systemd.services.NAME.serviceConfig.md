---
option: systemd.services.<name>.serviceConfig
related: systemd.services.<name>.script, systemd.services.<name>.unitConfig, systemd.services.<name>.environment
rank: 44
---

Detailed systemd settings for how the service runs: which user it runs as, whether it restarts on failure, the exact command (`ExecStart`), its type and security restrictions. Each key becomes a line in the `[Service]` section, with names from the systemd.service manual. You need this when the simpler options like `script` are not enough, for example to run as a non-root user or restart automatically. Left empty, systemd defaults apply, and the service runs as root. Mistakes, such as a wrong `Type`, can make the service fail or hang at startup.

```nix
systemd.services.myapp.serviceConfig.Restart = "on-failure";
```
