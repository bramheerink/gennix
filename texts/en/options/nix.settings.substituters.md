---
option: nix.settings.substituters
related: nix.settings.trusted-public-keys, nix.settings.trusted-users
rank: 16
---

Web addresses of binary caches: servers where Nix downloads ready-made packages instead of compiling them on your machine. The official cache `https://cache.nixos.org/` is always included. You add entries here when a project (for example a desktop or GPU tool) offers its own cache. Every cache you add must also have its signing key in `nix.settings.trusted-public-keys`, or Nix ignores it. Adding an untrustworthy cache means trusting whoever runs it with the software on your system.

```nix
nix.settings.substituters = [ "https://nix-community.cachix.org" ];
```
