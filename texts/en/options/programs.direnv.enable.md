---
option: programs.direnv.enable
related: programs.direnv.nix-direnv.enable, programs.git.enable
rank: 3
---

Installs direnv and hooks it into your shells. direnv automatically loads settings and tools when you enter a project folder that contains an `.envrc` file, and unloads them when you leave. Developers on NixOS use it to get each project's tools without installing them globally. It also enables nix-direnv, which makes this much faster for Nix-based projects. You need to log out and back in after enabling it. Leave it off if you do not develop software.

```nix
programs.direnv.enable = true;
```
