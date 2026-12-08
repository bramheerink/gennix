---
option: programs.bash.enable
related: users.defaultUserShell, programs.zsh.enable, programs.fish.enable, environment.shellAliases
rank: 4
---

Sets up Bash, the standard Linux command-line shell, with NixOS's system-wide settings such as aliases, prompt and completion. It is on by default and Bash is the default login shell for users. Leave it on even if you prefer another shell, because many scripts and the system itself expect Bash to be configured. If you turn it off, you need to set `users.defaultUserShell` or each user's shell to something else yourself.

```nix
programs.bash.enable = true;
```
