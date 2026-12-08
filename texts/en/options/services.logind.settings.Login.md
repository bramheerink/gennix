---
option: services.logind.settings.Login
related: services.journald.settings.Journal, services.upower.enable
rank: 3
---

Settings for systemd-logind, the service that tracks who is logged in and reacts to power events. Each key matches the `[Login]` section of logind.conf. Common uses: `HandleLidSwitch` decides what happens when you close a laptop lid (suspend, lock, ignore), `HandlePowerKey` what the power button does, and `IdleAction` what happens after inactivity. Left empty, systemd's defaults apply, such as suspending when the lid closes. Desktop environments may override some of these with their own power settings.

```nix
services.logind.settings.Login.HandleLidSwitch = "ignore";
```
