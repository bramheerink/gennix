---
option: programs.nushell.enable
related: users.users.<name>.shell, environment.shells, programs.bash.enable
rank: 4
---

Installs Nushell, a modern shell that treats command output as structured tables instead of plain text, which makes filtering and sorting data easier. To use it as your own shell, set `users.users.<name>.shell` to `pkgs.nushell`. Unlike the Bash, Zsh and Fish options, this does not add Nushell to `/etc/shells`; add it to `environment.shells` if a tool like `chsh` needs that. Nushell is not compatible with Bash scripts, so most people keep Bash as the system shell. Leave it off if you do not plan to use it.

```nix
programs.nushell.enable = true;
```
