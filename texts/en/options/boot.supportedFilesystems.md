---
option: boot.supportedFilesystems
related: fileSystems.<name>.fsType, boot.kernelPackages
rank: 13
---

Extra file system types the system should be able to read and mount, such as `ntfs` for Windows drives, `zfs`, or `exfat`. Types used in your `fileSystems` entries are added automatically, so you only need this for drives you plug in or mount later. Empty by default. Adding `zfs` pulls in a kernel module that may not support the newest kernels, which can make the rebuild fail. Disabling support for a file system you actually use for your root disk will make the machine unbootable.

```nix
boot.supportedFilesystems = [ "ntfs" ];
```
