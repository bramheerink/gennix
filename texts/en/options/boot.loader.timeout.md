---
option: boot.loader.timeout
related: boot.loader.systemd-boot.enable, boot.loader.systemd-boot.configurationLimit
rank: 4
---

How many seconds the boot menu waits before starting the default (newest) system. The default is `5`. A shorter time speeds up boot; `0` skips the menu unless you hold a key, which can make it hard to pick an older version after a bad update. Use `null` to wait forever until you choose. Being able to see the menu matters on NixOS, because choosing a previous generation there is the easiest way to recover from a broken configuration.

```nix
boot.loader.timeout = 3;
```
