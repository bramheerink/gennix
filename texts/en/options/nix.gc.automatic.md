---
option: nix.gc.automatic
related: nix.gc.dates, nix.gc.options, nix.optimise.automatic, nix.settings.auto-optimise-store
rank: 12
---

NixOS keeps old versions of software and old system generations around so you can roll back, which slowly fills your disk. Turning this on runs the garbage collector on a schedule, removing things that nothing uses anymore. It is off by default, so unless you clean up by hand with `nix-collect-garbage`, disk usage keeps growing. Most people enable it and pair it with `nix.gc.options` (for example deleting generations older than a few weeks) and pick a schedule with `nix.gc.dates`.

```nix
nix.gc.automatic = true;
```
