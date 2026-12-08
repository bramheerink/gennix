---
option: programs._1password.enable
related: programs._1password-gui.enable, nixpkgs.config
rank: 5
---

Installs the 1Password command-line tool `op`, which lets you read passwords and secrets from your 1Password vault in the terminal and in scripts. It is set up so that it can talk to the 1Password desktop app for unlocking. Turn it on if you use 1Password and want terminal access; leave it off otherwise. The desktop app itself is a separate setting. 1Password is non-free software, so `nixpkgs.config.allowUnfree` must be enabled.

```nix
programs._1password.enable = true;
```
