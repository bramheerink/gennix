---
option: programs.gamemode.enable
related: programs.steam.enable, security.polkit.enable
rank: 8
---

Installs Feral GameMode, a helper that temporarily tunes the system for gaming while a game runs, for example switching the CPU to maximum speed and raising the game's priority, then restores everything afterwards. Games have to request it, usually by launching them with `gamemoderun` (in Steam: `gamemoderun %command%` in the launch options). It also turns on polkit, which it uses to apply the changes. Leave it off if you do not play games.

```nix
programs.gamemode.enable = true;
```
