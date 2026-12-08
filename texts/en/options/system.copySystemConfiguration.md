---
option: system.copySystemConfiguration
related: system.autoUpgrade.enable
rank: 5
---

Saves a copy of your `configuration.nix` with every system build, so you can later see exactly which configuration a generation was made from at `/run/current-system/configuration.nix`. Handy as a simple record if you do not keep your configuration in git. Only that one file is copied, not files it imports. It does not work with flakes. Leaving it off has no downside if you track your configuration in version control.

```nix
system.copySystemConfiguration = true;
```
