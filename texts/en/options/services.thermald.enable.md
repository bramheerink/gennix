---
option: services.thermald.enable
related: services.tlp.enable, services.power-profiles-daemon.enable
rank: 5
---

thermald is a temperature control service, mainly for laptops and desktops with Intel processors. It watches temperature sensors and slows down the processor before it gets too hot, which can reduce fan noise and prevent overheating shutdowns. It does nothing useful on AMD systems. It can be used alongside `services.tlp.enable` or `services.power-profiles-daemon.enable`. Leave it off if your machine does not have thermal problems or does not use an Intel CPU.

```nix
services.thermald.enable = true;
```
