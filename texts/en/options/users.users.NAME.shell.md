---
option: users.users.<name>.shell
related: users.defaultUserShell, programs.zsh.enable, programs.fish.enable
rank: 13
---

The command-line shell this user gets when logging in, such as `pkgs.bashInteractive`, `pkgs.zsh` or `pkgs.fish`. If you pick zsh or fish, also enable it with `programs.zsh.enable = true;` or `programs.fish.enable = true;`, or the build may complain. Normal users get `users.defaultUserShell` automatically. Accounts without a normal-user setup default to a no-login shell, which blocks interactive logins. Setting an invalid shell can stop the user from logging in on the console and over SSH.

```nix
users.users.alice.shell = pkgs.zsh;
```
