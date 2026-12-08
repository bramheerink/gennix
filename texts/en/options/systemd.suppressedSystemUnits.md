---
option: systemd.suppressedSystemUnits
related: systemd.services, systemd.settings.Manager
rank: 3
---

A list of standard systemd units that NixOS should leave out completely, even though systemd normally ships them. This is a niche tool, mostly used to remove an upstream unit so it is not included, for example in the early boot environment. Leave it empty unless you know exactly why a unit must go. Removing the wrong unit can break core functions like logging, mounting disks or networking, and suppressing an essential boot unit can make the machine fail to boot.

```nix
systemd.suppressedSystemUnits = [ "systemd-backlight@.service" ];
```
