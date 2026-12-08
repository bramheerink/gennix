---
option: nix.nixPath
related: nix.channel.enable, nix.registry
rank: 5
---

The list of places Nix looks when a command or file refers to a name in angle brackets, such as `<nixpkgs>`. It decides which copy of the package collection tools like `nix-shell -p` use. With channels enabled (the classic setup), the default points at the system's `nixos` channel and your `/etc/nixos/configuration.nix`. You normally leave it alone. People using flakes sometimes change it so that old-style commands use the same package versions as their system.

```nix
nix.nixPath = [ "nixpkgs=/nix/var/nix/profiles/per-user/root/channels/nixos" ];
```
