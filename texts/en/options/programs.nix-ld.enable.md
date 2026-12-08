---
option: programs.nix-ld.enable
related: programs.nix-ld.libraries, programs.appimage.enable
rank: 15
---

Many programs downloaded from the internet, such as prebuilt binaries, language tools that fetch their own executables, or VS Code server extensions, expect a standard Linux layout and fail on NixOS with errors like `No such file or directory` even though the file exists. nix-ld fixes this by providing the missing loader and a set of common libraries. Turn it on if you regularly run such programs. Left off, those programs simply will not start.

```nix
programs.nix-ld.enable = true;
```
