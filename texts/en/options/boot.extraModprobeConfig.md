---
option: boot.extraModprobeConfig
related: boot.kernelModules, boot.blacklistedKernelModules, boot.kernelParams
rank: 8
---

Extra lines added to the system's `modprobe.conf`, the file that tells Linux how to load its drivers. It is mostly used to pass settings to a driver, for example `options snd-hda-intel power_save=0` to fix crackling audio, or to turn on a feature in a Wi-Fi or graphics driver. Empty by default, which means drivers use their own defaults. A wrong line is usually just ignored or makes one driver fail to load, but a bad option for a disk or graphics driver can leave you with a broken screen or missing hardware.

```nix
boot.extraModprobeConfig = "options snd-hda-intel power_save=0";
```
