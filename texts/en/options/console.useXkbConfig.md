---
option: console.useXkbConfig
related: console.keyMap, services.xserver.xkb.layout, services.xserver.xkb.options
rank: 3
---

Makes the text console use the same keyboard layout as your graphical desktop, taken from the `services.xserver.xkb` settings. This saves you from setting the layout twice and keeps custom options, like swapping Caps Lock and Escape, working on the console too. Off by default, in which case `console.keyMap` decides the console layout. Turn it on if you have already set a desktop layout and want the console, including the disk-unlock password prompt, to match it.

```nix
console.useXkbConfig = true;
```
