---
option: services.printing.drivers
related: services.printing.enable, services.avahi.enable
rank: 6
---

Extra printer drivers made available to the printing system (CUPS). Basic drivers from CUPS, Ghostscript and Samba are always included, but many printers need a vendor driver package: for example `pkgs.hplip` for HP, `pkgs.gutenprint` for many Canon and Epson models, or `pkgs.brlaser` for Brother lasers. Left empty, only printers that work with the built-in drivers or driverless IPP printing will be usable. Requires `services.printing.enable`.

```nix
services.printing.drivers = [ pkgs.hplip ];
```
