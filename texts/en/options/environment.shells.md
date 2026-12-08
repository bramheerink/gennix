---
option: environment.shells
related: users.users.<name>.shell, programs.zsh.enable, programs.fish.enable
rank: 5
---

The list of shells that users are allowed to use as their login shell, written to `/etc/shells`. Some programs, like `chsh` or certain login and FTP services, refuse shells that are not listed. `/bin/sh` is always included, and enabling shells through NixOS (for example `programs.zsh.enable`) adds them for you. You only need this if you set a user's shell to a package NixOS does not know about. If a user's login shell is missing here, some logins may be refused.

```nix
environment.shells = [ pkgs.nushell ];
```
