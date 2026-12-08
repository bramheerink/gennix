---
option: hardware.cpu.intel.updateMicrocode
related: hardware.enableRedistributableFirmware, hardware.cpu.amd.updateMicrocode
rank: 10
---

Loads the latest microcode, small firmware fixes from Intel, into the processor at every boot. These updates fix CPU bugs and security problems that would otherwise require a BIOS update. Off by default, but the installer usually turns it on in `hardware-configuration.nix` on Intel machines, tied to `hardware.enableRedistributableFirmware`. It only applies to Intel processors and is harmless to leave on. The microcode comes from its own package (`hardware.cpu.intel.microcodePackage`), so it works even if the redistributable firmware option is off.

```nix
hardware.cpu.intel.updateMicrocode = true;
```
