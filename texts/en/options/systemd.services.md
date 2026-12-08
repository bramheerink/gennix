---
option: systemd.services
related: systemd.services.<name>.script, systemd.services.<name>.wantedBy, systemd.services.<name>.serviceConfig, systemd.timers.<name>.timerConfig
rank: 2
---

The list of your own background services (daemons) that systemd should know about. Each entry, named after the service, describes what program to run, when to start it and with which settings; NixOS turns it into a regular systemd unit file. You use this to run a script or program on boot that has no ready-made NixOS option. NixOS modules also add their own entries here. Left empty, only services from other modules exist. A badly written service can hang the boot process or break something it depends on, so test changes before rebooting.

```nix
systemd.services.backup.script = "rsync -a /home/alice/ /mnt/backup/";
```
