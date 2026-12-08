---
option: console.font
related: console.keyMap, console.earlySetup, console.packages
rank: 5
---

The font used on the text consoles, the full-screen text login you get with Ctrl+Alt+F2 or when no desktop is running. By default (`null`) the kernel picks a built-in font, and on very high-resolution screens it already uses a larger one. Set a font name such as `"Lat2-Terminus16"`, which comes with the standard console tools, or a path to a font file, if text is too small or you need characters the default font lacks. Larger fonts such as `"ter-v32n"` come from the `terminus_font` package, which you then add to `console.packages`.

```nix
console.font = "Lat2-Terminus16";
```
