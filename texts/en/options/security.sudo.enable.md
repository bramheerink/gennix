---
option: security.sudo.enable
related: security.sudo.extraRules, security.sudo.wheelNeedsPassword, users.users.<name>.extraGroups, security.run0.enable
rank: 4
---

Enables `sudo`, the command normal users run to perform administrator tasks such as `sudo nixos-rebuild switch`. By default members of the `wheel` group can use it with their password. Leave it on. If you turn it off without another working method (such as `run0` or a known root password), you lose administrator access from your user account and may be unable to change the system anymore.

```nix
security.sudo.enable = true;
```
