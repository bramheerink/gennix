---
option: users.users.<name>.extraGroups
related: users.users.<name>.group, users.groups, security.sudo.enable, virtualisation.docker.enable
rank: 23
---

Additional groups the user belongs to, which give access to extra things. Common ones are `wheel` (allowed to use `sudo`), `networkmanager` (change network settings), `video`, `audio`, `docker` and `libvirtd`. Add a group here when a program says you need to be in it. Left empty, the user only has their primary group and cannot run admin commands. Changes take effect after logging out and back in. Be careful: groups like `wheel` or `docker` effectively give full control over the machine.

```nix
users.users.alice.extraGroups = [ "wheel" "networkmanager" ];
```
