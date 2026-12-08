---
option: boot.kernel.sysctl
related: boot.kernelParams, boot.zswap.enable
rank: 11
---

Tuning knobs of the running Linux kernel, the same settings you would otherwise change with the `sysctl` command or in `/etc/sysctl.conf`. Common uses are `"vm.swappiness"` to control how eagerly memory is swapped to disk, `"net.ipv4.ip_forward"` to let the machine act as a router, or raising `"fs.inotify.max_user_watches"` for development tools. Names must be written in quotes. Empty by default, so the kernel and NixOS defaults apply. Bad network values can cut off remote access, and unusual memory settings can make the system sluggish or unstable.

```nix
boot.kernel.sysctl."vm.swappiness" = 10;
```
