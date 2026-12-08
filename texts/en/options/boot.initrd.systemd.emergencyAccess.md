---
option: boot.initrd.systemd.emergencyAccess
related: systemd.enableEmergencyMode
rank: 2
---

Decides whether you can get a rescue shell when something fails very early in boot (in the systemd-based initrd, before the root disk is mounted). `false`, the default, gives no shell. `true` gives a root shell without any password, which is convenient for fixing a broken system but lets anyone with physical access take over the machine. Safer is to set this option to a hashed password (as made by `mkpasswd`), so the rescue shell asks for it; your normal root password is not used here. For later boot problems see `systemd.enableEmergencyMode`.

```nix
boot.initrd.systemd.emergencyAccess = true;
```
