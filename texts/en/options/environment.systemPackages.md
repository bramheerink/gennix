---
option: environment.systemPackages
related: users.users.<name>.packages, nixpkgs.config.allowUnfree, fonts.packages
rank: 55
---

The list of programs installed for everyone on the machine. This is the usual place to add software such as `firefox`, `git` or `vim`: add the package name, rebuild, and the program is available to all users. Removing a name and rebuilding uninstalls it. Empty by default apart from a basic set NixOS always includes. Package names can be found with `nix search nixpkgs` or on search.nixos.org. For software only one person needs, `users.users.<name>.packages` is an alternative.

```nix
environment.systemPackages = with pkgs; [ git vim firefox ];
```
