---
option: fileSystems.<name>.depends
related: fileSystems.<name>.device, fileSystems.<name>.options, fileSystems.<name>.fsType
rank: 2
---

Other paths that must be mounted before this file system. NixOS already handles the obvious cases, such as mounting `/` before `/home`, so this is only needed for special setups, for example a bind mount or overlay whose source lives on another file system mounted at an unrelated place. Empty by default. Getting the order wrong, or creating a loop between mounts, can make the mount fail at boot, which may drop the system into emergency mode if the file system is required.

```nix
fileSystems."/srv/share".depends = [ "/mnt/data" ];
```
