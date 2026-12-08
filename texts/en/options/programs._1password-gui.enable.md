---
option: programs._1password-gui.enable
related: programs._1password-gui.polkitPolicyOwners, programs._1password.enable, nixpkgs.config
rank: 5
---

Installs the 1Password desktop app and sets up the helper it needs to talk to the 1Password browser extension, using a dedicated `onepassword` group. Installing it this way, rather than as a plain package, is what makes the browser integration work. Leave it off if you do not use 1Password. It is non-free software, so `nixpkgs.config.allowUnfree` must be enabled. To unlock it with your system password or fingerprint, also list your user in `programs._1password-gui.polkitPolicyOwners`.

```nix
programs._1password-gui.enable = true;
```
