---
option: hardware.sane.enable
related: hardware.sane.extraBackends, users.users.<name>.extraGroups, services.printing.enable
rank: 6
---

Turns on support for scanners through SANE, the standard Linux scanning system, so programs like Simple Scan or Document Scanner can use your scanner. Off by default. Users need to be in the `scanner` group, or `lp` for combined printer-scanners, to access the device; add the group in `users.users.<name>.extraGroups`. Many brand-specific scanners need extra drivers via `hardware.sane.extraBackends`, for example `hplipWithPlugin` for HP devices.

```nix
hardware.sane.enable = true;
```
