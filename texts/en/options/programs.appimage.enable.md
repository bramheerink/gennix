---
option: programs.appimage.enable
related: programs.appimage.binfmt, programs.nix-ld.enable, services.flatpak.enable
rank: 5
---

Installs `appimage-run`, a helper that makes downloaded AppImage files work on NixOS. AppImages expect a typical Linux layout that NixOS does not have, so they usually fail to start on their own. With this enabled you run them as `appimage-run MyApp.AppImage`. It also turns on FUSE, which AppImages need. Leave it off if you get all your software from NixOS packages or Flatpak. For starting AppImages directly, also enable `programs.appimage.binfmt`.

```nix
programs.appimage.enable = true;
```
