---
option: nix.settings.allowed-users
related: nix.settings.trusted-users
rank: 5
---

Which users may use Nix at all, by talking to the Nix daemon that builds and installs software. The default `*` lets everyone. You can list user names, or groups with an `@` prefix such as `@wheel`. Restricting it can make sense on shared servers. Be careful: users not on the list cannot run any Nix commands, and if you leave yourself out you will not be able to install software or rebuild except as root. Trusted users are always allowed.

```nix
nix.settings.allowed-users = [ "@wheel" ];
```
