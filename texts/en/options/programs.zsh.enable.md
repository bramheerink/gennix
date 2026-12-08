---
option: programs.zsh.enable
related: users.users.<name>.shell, users.defaultUserShell, programs.bash.enable, programs.fish.enable
rank: 12
---

Sets up Zsh, a popular shell with rich tab completion and many themes and plugins, with NixOS's system-wide settings, and makes it a valid login shell. This alone does not switch anyone to Zsh: set `users.users.<name>.shell = pkgs.zsh;` for your user, or `users.defaultUserShell` for everyone. If you set a user's shell to Zsh without enabling this, the rebuild stops with an error, because that user would lack the normal system paths and might not be able to log in.

```nix
programs.zsh.enable = true;
```
