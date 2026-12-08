---
option: programs.appimage.binfmt
related: programs.appimage.enable, programs.nix-ld.enable
rank: 5
---

AppImages are single-file Linux apps you download from websites. They normally do not run directly on NixOS. With this on, the system recognizes AppImage files and automatically runs them through the `appimage-run` helper, so you can just make the file executable and double-click or start it like any program. Off by default, in which case you have to start them as `appimage-run MyApp.AppImage`. Requires `programs.appimage.enable`.

```nix
programs.appimage.binfmt = true;
```
