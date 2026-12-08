---
option: fonts.fontDir.enable
related: fonts.packages, services.flatpak.enable
rank: 2
---

Creates a single folder, `/run/current-system/sw/share/X11/fonts`, that links to all installed fonts. Modern programs find fonts through fontconfig and do not need this, so it is off by default. Turn it on for older X11 programs, or for software such as Flatpak apps or some Java programs that look for fonts in a fixed folder and otherwise show missing or wrong fonts. Enabling it has no real downside apart from a little extra work during rebuilds.

```nix
fonts.fontDir.enable = true;
```
