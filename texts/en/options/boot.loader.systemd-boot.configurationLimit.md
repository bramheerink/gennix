---
option: boot.loader.systemd-boot.configurationLimit
related: boot.loader.systemd-boot.enable, nix.gc.automatic, boot.loader.timeout
rank: 5
---

How many past system versions (generations) are listed in the systemd-boot menu. Every rebuild adds an entry and copies its kernel to the boot partition, which is often small. With the default `null` there is no limit, so after many updates the boot partition can fill up and rebuilds fail. Setting a number such as `10` keeps only the newest entries. Older generations then disappear from the menu, so you cannot boot back to them, but they are not deleted from disk until garbage collection.

```nix
boot.loader.systemd-boot.configurationLimit = 10;
```
