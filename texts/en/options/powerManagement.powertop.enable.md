---
option: powerManagement.powertop.enable
related: powerManagement.enable, services.auto-cpufreq.enable, powerManagement.cpuFreqGovernor
rank: 3
---

Runs powertop's automatic tuning every time the computer starts. Powertop switches many devices, such as USB ports, disks and network cards, into their power-saving modes, which can noticeably improve laptop battery life. Off by default. The trade-off is that aggressive power saving sometimes causes problems, most commonly USB mice or keyboards that pause or stop responding until you move or press them. If that happens, turn this off again.

```nix
powerManagement.powertop.enable = true;
```
