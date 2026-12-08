---
option: nix.settings
related: nix.settings.experimental-features, nix.settings.substituters, nix.settings.trusted-users, nix.settings.auto-optimise-store
rank: 7
---

The settings for the Nix package manager, written as names and values instead of a raw text file. NixOS turns them into `/etc/nix/nix.conf`. Here you can enable flakes, add extra download caches, give users extra rights, limit parallel builds and more; any setting from the Nix manual can be used. Left empty, NixOS still writes sensible defaults, such as the official binary cache and the `root` trusted user. Changes take effect after a rebuild, when the Nix daemon is restarted.

```nix
nix.settings.experimental-features = [ "nix-command" "flakes" ];
```
