---
option: nix.settings.trusted-public-keys
related: nix.settings.substituters
rank: 11
---

The signing keys Nix accepts for packages downloaded from binary caches. A download is only used if it was signed by one of these keys, which protects against tampered packages. The key for the official cache is always included. When you add a cache under `nix.settings.substituters`, its provider publishes a matching key that goes here. A wrong key means downloads from that cache are rejected and packages get compiled locally; adding a key you do not trust lets its owner supply any software to your system.

```nix
nix.settings.trusted-public-keys = [ "nix-community.cachix.org-1:mB9FSh9qf2dCimDSUo8Zy7bkq5CX+/rkCWyvRCYg3Fs=" ];
```
