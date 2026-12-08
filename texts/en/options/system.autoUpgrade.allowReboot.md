---
option: system.autoUpgrade.allowReboot
related: system.autoUpgrade.enable, system.autoUpgrade.rebootWindow, system.autoUpgrade.dates
rank: 5
---

Lets automatic upgrades reboot the machine when the update changed the kernel or other boot-critical parts, so those changes actually take effect. Otherwise the new system is only switched to without a reboot, and the new kernel waits until you restart yourself. Useful for unattended servers; be careful on desktops, where an unexpected reboot loses unsaved work. Use `system.autoUpgrade.rebootWindow` to restrict reboots to certain hours. Only matters with `system.autoUpgrade.enable`.

```nix
system.autoUpgrade.allowReboot = true;
```
