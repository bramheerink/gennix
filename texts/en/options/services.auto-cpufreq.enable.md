---
option: services.auto-cpufreq.enable
related: powerManagement.cpuFreqGovernor, powerManagement.powertop.enable, services.power-profiles-daemon.enable, services.tlp.enable
rank: 5
---

Runs auto-cpufreq, a background service that automatically adjusts CPU speed and power-saving based on whether a laptop is on battery or plugged in, and how busy it is. It aims for longer battery life without manual tweaking. It cannot run together with power-profiles-daemon: GNOME and Plasma turn that on, and NixOS stops the rebuild with an error until you set `services.power-profiles-daemon.enable = false`. Also avoid combining it with TLP, since both change the same settings. Leave it off on desktops.

```nix
services.auto-cpufreq.enable = true;
```
