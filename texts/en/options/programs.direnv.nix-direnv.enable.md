---
option: programs.direnv.nix-direnv.enable
related: programs.direnv.enable
rank: 2
---

Uses nix-direnv, a faster replacement for direnv's built-in Nix support. It remembers each project's Nix environment, so entering a folder is nearly instant after the first time, and the environment is protected from being deleted by garbage collection. It is on by default whenever `programs.direnv.enable` is on. Turn it off only if you want direnv's plain built-in behavior, which re-evaluates the environment every time and is noticeably slower.

```nix
programs.direnv.nix-direnv.enable = true;
```
