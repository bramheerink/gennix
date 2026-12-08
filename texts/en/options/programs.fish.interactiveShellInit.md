---
option: programs.fish.interactiveShellInit
related: programs.fish.enable, programs.fish.shellAliases
rank: 4
---

Fish commands that run every time someone opens an interactive Fish shell, for all users. It is the system-wide place for things like setting a greeting, enabling a prompt tool or defining key bindings. Users can still have their own `~/.config/fish/config.fish` on top of this. Left empty, Fish starts with its normal defaults. A mistake here shows errors whenever a terminal opens, but does not break the system. Requires `programs.fish.enable`.

```nix
programs.fish.interactiveShellInit = "set -g fish_greeting";
```
