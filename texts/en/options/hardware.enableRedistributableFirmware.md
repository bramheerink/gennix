---
option: hardware.enableRedistributableFirmware
related: hardware.enableAllFirmware, hardware.cpu.intel.updateMicrocode, hardware.cpu.amd.updateMicrocode
rank: 9
---

Installs firmware files that manufacturers allow to be shared, which many Wi-Fi cards, Bluetooth chips, graphics cards and CPUs need to work at all. The installer usually turns this on in `hardware-configuration.nix`. If it is off, some hardware, most often Wi-Fi, silently does not work. It follows `hardware.enableAllFirmware` by default. Turning it on is safe and recommended for nearly every desktop or laptop; the only cost is some extra disk space.

```nix
hardware.enableRedistributableFirmware = true;
```
