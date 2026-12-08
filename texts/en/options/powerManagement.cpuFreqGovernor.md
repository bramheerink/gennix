---
option: powerManagement.cpuFreqGovernor
related: powerManagement.enable, services.auto-cpufreq.enable, powerManagement.powertop.enable
rank: 9
---

The governor is the rule the processor uses to decide how fast to run. Common values are `powersave` (save energy), `performance` (always fast) and `ondemand` or `schedutil` (speed up when busy). Left empty, the kernel's default applies, though `hardware-configuration.nix` may already set one. Laptop users sometimes choose `powersave` for longer battery life. Which values exist depends on your CPU driver; many modern Intel and AMD systems only offer `performance` and `powersave`. Tools like auto-cpufreq or power-profiles-daemon may overrule this setting.

```nix
powerManagement.cpuFreqGovernor = "powersave";
```
