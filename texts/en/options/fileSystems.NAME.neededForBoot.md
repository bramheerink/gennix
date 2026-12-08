---
option: fileSystems.<name>.neededForBoot
related: fileSystems.<name>.device, boot.initrd.availableKernelModules
rank: 6
---

Mounts this file system very early, during the initial startup stage, instead of later with the other mounts. Normally only core paths like `/`, `/nix` and `/var` need this, and NixOS does that for them automatically. Turn it on for another mount that early boot depends on, for example a separate partition holding secrets or keys needed to set up the system. Off by default. A file system marked this way that cannot be mounted, because of a wrong device or missing driver, stops the boot.

```nix
fileSystems."/persist".neededForBoot = true;
```
