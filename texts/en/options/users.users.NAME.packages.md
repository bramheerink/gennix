---
option: users.users.<name>.packages
related: environment.systemPackages, users.users.<name>.isNormalUser
rank: 8
---

Programs installed only for this user, as opposed to `environment.systemPackages`, which installs them for everyone. They appear in the user's command path after the next login. Use it to keep personal tools, such as an editor or a game, separate from what the whole system needs. Left empty, the user simply sees the system-wide programs. Removing a package here removes it from the user's path at the next switch, but their settings files in the home directory stay.

```nix
users.users.alice.packages = [ pkgs.firefox pkgs.vlc ];
```
