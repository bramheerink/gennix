---
option: fonts.packages
related: fonts.enableDefaultPackages, fonts.fontconfig.defaultFonts.monospace, fonts.fontDir.enable
rank: 11
---

Font packages to install for the whole system, so every program can use them. Add fonts here when you want, for example, `noto-fonts` for wide language support, `noto-fonts-color-emoji` for emoji, or a programming font like `fira-code`. Installing a font in `environment.systemPackages` does not make it visible to programs; this option does. Empty by default apart from a basic set NixOS adds when `fonts.enableDefaultPackages` is on. Rebuild and restart your programs to see new fonts.

```nix
fonts.packages = with pkgs; [ noto-fonts noto-fonts-color-emoji fira-code ];
```
