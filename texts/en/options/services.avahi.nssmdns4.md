---
option: services.avahi.nssmdns4
related: services.avahi.enable, services.printing.enable
rank: 5
---

Lets ordinary programs look up names ending in `.local` (like `printer.local` or `raspberrypi.local`) through Avahi over IPv4. Without it, Avahi may still announce your machine, but commands like `ping raspberrypi.local` or adding a printer by its `.local` name fail to find anything. It is commonly enabled together with printing. Requires `services.avahi.enable`.

```nix
services.avahi.nssmdns4 = true;
```
