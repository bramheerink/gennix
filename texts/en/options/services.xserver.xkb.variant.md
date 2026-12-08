---
option: services.xserver.xkb.variant
related: services.xserver.xkb.layout, services.xserver.xkb.options
rank: 5
---

A variant of the chosen keyboard layout, such as `intl` for US International with dead keys for accents, `dvorak`, or `colemak`. Left empty, the standard version of the layout is used. With multiple layouts, give one variant per layout separated by commas, leaving a position empty for the standard one. NixOS checks the combination of layout, variant and options while building, so a variant that does not exist for the layout makes the rebuild fail with an error instead of producing a broken keyboard setup.

```nix
services.xserver.xkb.variant = "intl";
```
