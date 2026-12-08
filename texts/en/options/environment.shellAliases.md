---
option: environment.shellAliases
related: environment.variables, programs.zsh.enable, users.users.<name>.shell
rank: 5
---

Short command names that expand to longer commands in every user's shell, for example `ll` for `ls -l` or `rebuild` for `sudo nixos-rebuild switch`. They apply to bash, and to other shells such as zsh or fish when those are enabled through NixOS. Empty by default apart from a few aliases NixOS defines itself. Aliases only work when typed in an interactive shell, not in scripts. Open a new terminal after rebuilding to get them.

```nix
environment.shellAliases.ll = "ls -l";
```
