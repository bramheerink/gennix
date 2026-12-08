---
option: programs.git.enable
related: programs.git.config, programs.git.lfs.enable
rank: 8
---

Installs Git, the version control tool used by most software projects, and lets you write system-wide Git settings in your configuration through `programs.git.config`. Many NixOS users need Git anyway, for example to keep their configuration under version control or to use flakes. Leave it off if you install Git another way or do not need it. Personal settings such as your name and email can still go in your own `~/.gitconfig`.

```nix
programs.git.enable = true;
```
