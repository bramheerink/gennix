---
option: system.autoUpgrade.enable
related: system.autoUpgrade.dates, system.autoUpgrade.allowReboot, system.autoUpgrade.flake, nix.gc.automatic
rank: 5
---

Updates NixOS automatically on a schedule: a timer runs `nixos-rebuild switch --upgrade` daily by default, fetching the latest packages from your channel and applying them. Good for servers or machines you do not want to maintain by hand. Because NixOS keeps old generations, you can roll back from the boot menu if an update causes trouble. If you use flakes, set `system.autoUpgrade.flake`. Kernel updates take effect only after a reboot, see `allowReboot`.

```nix
system.autoUpgrade.enable = true;
```
