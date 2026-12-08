---
option: fileSystems.<name>.device
related: fileSystems.<name>.fsType, fileSystems.<name>.options, boot.initrd.availableKernelModules
rank: 17
---

Which disk or partition to mount at this location. It can be a device path like `/dev/sda2`, but more reliable is a stable identifier such as `/dev/disk/by-uuid/...` or `/dev/disk/by-label/nixos`, because device names can change between boots. For network shares it is the server address, and for bind mounts it is the source folder. The installer fills this in for `/` and `/boot` in `hardware-configuration.nix`. A wrong value for the root or boot file system makes the machine fail to boot.

```nix
fileSystems."/data".device = "/dev/disk/by-label/data";
```
