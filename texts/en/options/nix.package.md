---
option: nix.package
related: nix.settings, nix.enable
rank: 11
---

Which version of the Nix package manager the system uses. The default is the version that ships with your NixOS release, which is tested together with it. People change it to try a newer Nix or an alternative implementation such as Lix. Leave it at the default unless you have a specific reason. A broken or incompatible version can stop `nixos-rebuild` from working, and then you can only recover by booting an older generation from the boot menu.

```nix
nix.package = pkgs.nixVersions.latest;
```
