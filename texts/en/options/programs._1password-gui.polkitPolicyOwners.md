---
option: programs._1password-gui.polkitPolicyOwners
related: programs._1password-gui.enable, programs._1password.enable, security.polkit.enable
rank: 5
---

The user names that may unlock 1Password using the system's own authentication, for example your login password or fingerprint, instead of typing the 1Password master password every time. This also matters for the command-line tool's integration with the app. Left empty, nobody gets this convenience, and system authentication unlock will not work. Usually you put just your own user name here. Only has an effect when `programs._1password-gui.enable` is on.

```nix
programs._1password-gui.polkitPolicyOwners = [ "alice" ];
```
