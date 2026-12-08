---
option: services.gvfs.enable
related: services.udisks2.enable, services.tumbler.enable
rank: 8
---

GVfs is the background service that lets file managers such as Nautilus or Thunar browse things that are not ordinary folders: the trash, phones over MTP, network shares (SMB, SFTP), and automatic mounting of USB sticks. Turning it on also enables `services.udisks2.enable` and FUSE support. GNOME turns this on by itself; on lighter desktops or window managers you often need to switch it on manually. If left off, the trash, phone access and network locations in your file manager may be missing or show errors.

```nix
services.gvfs.enable = true;
```
