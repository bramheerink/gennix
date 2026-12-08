---
option: environment.variables
related: environment.sessionVariables, environment.shellAliases
rank: 8
---

Environment variables set when a shell starts, through `/etc/profile` and similar files, for all users. Use it for settings like `EDITOR = "vim"`, or variables your tools need. Empty by default apart from what NixOS sets itself. A list value is joined with colons. These are read when a shell starts, so programs launched directly from a graphical desktop may not see them; for those, `environment.sessionVariables` is usually the better choice. Open a new terminal after rebuilding to pick up changes.

```nix
environment.variables.EDITOR = "vim";
```
