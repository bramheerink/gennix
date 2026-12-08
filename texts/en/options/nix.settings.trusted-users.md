---
option: nix.settings.trusted-users
related: nix.settings.allowed-users, nix.settings.substituters
rank: 15
---

Users who get extra power over the Nix daemon, such as adding their own binary caches or importing unsigned packages. `root` is always trusted. You can list user names, or groups with an `@` prefix, like `@wheel` for administrators. People add their own user here when tools like devenv or Cachix ask for it. Being trusted is effectively the same as having root access, because a trusted user can make the system run anything, so only list people who already have admin rights.

```nix
nix.settings.trusted-users = [ "root" "@wheel" ];
```
