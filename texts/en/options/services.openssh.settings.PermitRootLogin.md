---
option: services.openssh.settings.PermitRootLogin
related: services.openssh.settings.PasswordAuthentication, users.users.<name>.extraGroups, security.sudo.enable
rank: 9
---

Whether the administrator account `root` may log in directly over SSH. The default `prohibit-password` allows root only with an SSH key, never with a password. `no` blocks root entirely, which is the safest choice if you log in as a normal user and use `sudo`. `yes` allows password logins as root and is risky on any machine reachable from the internet. Setting `no` without a working normal user that can use `sudo` can lock you out of administration.

```nix
services.openssh.settings.PermitRootLogin = "no";
```
