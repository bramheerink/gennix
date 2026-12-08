---
option: boot.kernelParams
related: boot.kernelPackages, boot.kernel.sysctl, boot.extraModprobeConfig
rank: 15
---

Extra options passed to the Linux kernel when it starts, the same as editing the kernel command line in the boot menu. They are used for hardware workarounds, such as `nvidia-drm.modeset=1`, `mem_sleep_default=deep` for laptop sleep, or `quiet` to hide boot messages. Empty by default, which suits most machines. A wrong parameter can stop the system from booting or disable hardware, so change one at a time; you can boot an older generation from the boot menu if a change goes wrong.

```nix
boot.kernelParams = [ "quiet" "mem_sleep_default=deep" ];
```
