---
option: security.sudo.extraRules
related: security.sudo.enable, security.sudo.wheelNeedsPassword
rank: 4
---

Extra rules for `sudo`, for example letting one user run a specific command without a password, or restricting what someone may run. Each rule lists users or groups, the allowed commands and options such as `NOPASSWD`. Order matters: more specific rules should come after general ones. A careless rule can give someone full root access without a password, and since NixOS commands live in long paths, use `/run/current-system/sw/bin/...` paths for commands.

```nix
security.sudo.extraRules = [ { users = [ "alice" ]; commands = [ { command = "/run/current-system/sw/bin/systemctl"; options = [ "NOPASSWD" ]; } ]; } ];
```
