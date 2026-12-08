---
option: programs.nix-ld.libraries
related: programs.nix-ld.enable
rank: 4
---

The shared libraries that programs started through nix-ld can use. NixOS already adds a basic set such as zlib, zstd, OpenSSL, curl, systemd and the C++ runtime. If a downloaded program still fails with a message about a missing `.so` file, add the package that provides it here. Your list is added to the built-in set rather than replacing it, so you only need to list the extra packages. Only matters when `programs.nix-ld.enable` is on.

```nix
programs.nix-ld.libraries = with pkgs; [ stdenv.cc.cc zlib openssl libGL ];
```
