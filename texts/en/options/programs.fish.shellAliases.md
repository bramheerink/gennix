---
option: programs.fish.shellAliases
related: programs.fish.enable, environment.shellAliases, programs.fish.interactiveShellInit
rank: 2
---

Short command names (aliases) available to every user in Fish, each mapping to a longer command, for example `ll` for `ls -l`. Entries here take priority over the shared `environment.shellAliases` for Fish users. Left empty, Fish only has the shared aliases. Useful if you want the same shortcuts on every account without each person editing their own config. Requires `programs.fish.enable`.

```nix
programs.fish.shellAliases = { ll = "ls -l"; rebuild = "sudo nixos-rebuild switch"; };
```
