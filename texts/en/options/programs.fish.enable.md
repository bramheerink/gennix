---
option: programs.fish.enable
related: users.users.<name>.shell, programs.fish.shellAliases, programs.fish.interactiveShellInit, users.defaultUserShell
rank: 10
---

Sets up Fish, a friendly command-line shell with suggestions as you type, colors and easy configuration, and makes it a valid login shell. Enabling this alone does not switch your account to Fish; you also set `users.users.<name>.shell` to `pkgs.fish` for your user. Using this option rather than only installing the package also makes NixOS's paths and completions work correctly in Fish. Leave it off if you are happy with Bash.

```nix
programs.fish.enable = true;
```
