---
option: services.locate.enable
related: services.locate.interval, services.locate.package, services.locate.prunePaths
rank: 5
---

Makes the `locate` command available and keeps its database up to date, so you can find files by name almost instantly (for example `locate invoice.pdf`) instead of slowly searching the disk. NixOS rebuilds the file index every day at 02:15 by default (see `services.locate.interval`), using the plocate package. Until the first update has run, `locate` finds nothing. Leave it off if you do not use the command; it costs some disk activity during each update.

```nix
services.locate.enable = true;
```
