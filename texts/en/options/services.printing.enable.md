---
option: services.printing.enable
related: services.printing.drivers, services.avahi.enable, services.avahi.nssmdns4
rank: 14
---

Turns on CUPS, the standard Linux printing system, so you can add printers and print from applications. Printers are then managed through your desktop's printer settings or the CUPS web page at `http://localhost:631`. Many printers need a driver from `services.printing.drivers`. To find network printers automatically, also enable `services.avahi.enable` with `services.avahi.nssmdns4`. Left off, there is no printing at all.

```nix
services.printing.enable = true;
```
