---
option: users.defaultUserShell
related: users.users.<name>.shell, programs.zsh.enable, programs.fish.enable
rank: 6
---

The command-line shell that normal user accounts get when you have not chosen one for a specific user. Normal users (`isNormalUser = true`) use this automatically. You can give a package such as `pkgs.zsh` or `pkgs.fish`; in that case also enable the matching program, for example `programs.zsh.enable = true;`, so it is set up properly. Left at the default, users get the standard Bash shell. A shell path that does not exist can stop users from logging in on the console or over SSH.

```nix
users.defaultUserShell = pkgs.zsh;
```
