---
option: powerManagement.enable
related: powerManagement.cpuFreqGovernor, powerManagement.powertop.enable, services.auto-cpufreq.enable
rank: 5
---

Turns on NixOS's basic power management, including support for suspend (sleep) and the power-saving features that matter on laptops. It is on by default and there is rarely a reason to turn it off. If you disable it, suspend and related power features may not work properly. Finer control over CPU speed and battery behavior comes from other settings, such as a CPU governor or tools like auto-cpufreq and powertop.

```nix
powerManagement.enable = true;
```
