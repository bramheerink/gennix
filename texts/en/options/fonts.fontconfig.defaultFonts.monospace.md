---
option: fonts.fontconfig.defaultFonts.monospace
related: fonts.packages, fonts.fontconfig.defaultFonts.sansSerif, fonts.fontconfig.defaultFonts.serif
rank: 6
---

The font programs use when they ask for a generic fixed-width (monospace) font, as in terminals and code editors that have no font set of their own. The default is `"DejaVu Sans Mono"`. List one or more font family names in order of preference; later fonts are used for characters the first lacks, which helps with other languages or symbols. The font must be installed, usually through `fonts.packages`, or the setting is ignored. Desktop environments and apps with their own font setting may override this.

```nix
fonts.fontconfig.defaultFonts.monospace = [ "JetBrains Mono" ];
```
