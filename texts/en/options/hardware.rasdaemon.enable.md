---
option: hardware.rasdaemon.enable
related: boot.loader.systemd-boot.memtest86.enable
rank: 2
---

Runs `rasdaemon`, a background service that records hardware error reports from the kernel, such as memory (ECC) errors, CPU machine-check errors, and PCIe faults. It is mostly useful on servers and workstations with ECC memory, to spot failing RAM or hardware before it causes crashes. Off by default. On an ordinary desktop or laptop it usually has little to report. Recorded errors can be viewed with the `ras-mc-ctl` tool it installs.

```nix
hardware.rasdaemon.enable = true;
```
