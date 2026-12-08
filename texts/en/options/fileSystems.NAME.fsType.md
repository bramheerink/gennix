---
option: fileSystems.<name>.fsType
related: fileSystems.<name>.device, fileSystems.<name>.options, boot.supportedFilesystems
rank: 17
---

The type of file system on the device, such as `"ext4"`, `"btrfs"`, `"vfat"` for an EFI partition, `"ntfs"` for a Windows disk, or `"nfs"` for a network share. NixOS uses it both to mount the disk and to include the right drivers. The installer detects the types for your system disks. It must match what is actually on the device; a mismatch means the mount fails, and if that is your root file system the machine will not boot. Find the real type with `lsblk -f`.

```nix
fileSystems."/data".fsType = "ext4";
```
