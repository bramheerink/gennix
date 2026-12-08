---
option: programs.atuin.enable
related: programs.zsh.enable, programs.fish.enable, programs.bash.enable
rank: 2
---

Installs Atuin, a replacement for your shell history. It records the commands you type in a searchable database and replaces the usual Ctrl+R history search with a full-screen search. It can optionally sync history between your machines through a server. NixOS hooks it into Bash, Zsh and Fish automatically. Leave it off if the normal shell history is enough for you; nothing changes about your shell then.

```nix
programs.atuin.enable = true;
```
