---
option: fileSystems.<name>.options
related: fileSystems.<name>.device, fileSystems.<name>.fsType, fileSystems.<name>.depends
rank: 12
---

Mount options for this file system, the same ones you would put in `/etc/fstab`. Common examples are `"noatime"` to reduce disk writes, `"compress=zstd"` for btrfs, `"nofail"` so boot continues if an external drive is missing, or `"x-systemd.automount"` to mount only when first accessed. The default is `[ "defaults" ]`. An option the file system does not understand makes the mount fail; for the root file system that means the machine will not boot, so add `nofail` only to non-essential drives.

```nix
fileSystems."/data".options = [ "noatime" "nofail" ];
```
