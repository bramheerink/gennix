---
option: hardware.cpu.amd.updateMicrocode
related: hardware.enableRedistributableFirmware, hardware.cpu.intel.updateMicrocode
rank: 5
---

Loads the latest microcode, small firmware fixes from AMD, into the processor at every boot. These updates fix CPU bugs and security problems that would otherwise require a BIOS update. Off by default, but the installer usually turns it on in `hardware-configuration.nix` on AMD machines, tied to `hardware.enableRedistributableFirmware`. It only applies to AMD processors and is harmless to leave on. The microcode comes from its own package (`hardware.cpu.amd.microcodePackage`), so it works even if the redistributable firmware option is off.

```nix
hardware.cpu.amd.updateMicrocode = true;
```
