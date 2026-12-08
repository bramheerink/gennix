---
option: console.keyMap
related: console.useXkbConfig, services.xserver.xkb.layout, console.font
rank: 5
---

The keyboard layout for the text consoles, the screens you reach with Ctrl+Alt+F2 or see before a desktop starts, including the password prompt for an encrypted disk. The default is `"us"`. Set it to your layout, such as `"de"`, `"fr"` or `"uk"`, so the keys type what is printed on them. This does not change the layout inside a graphical desktop; that is set with `services.xserver.xkb.layout`. Alternatively, `console.useXkbConfig` copies the desktop layout to the console.

```nix
console.keyMap = "de";
```
