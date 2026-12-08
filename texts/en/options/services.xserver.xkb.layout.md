---
option: services.xserver.xkb.layout
related: services.xserver.xkb.variant, services.xserver.xkb.options, console.useXkbConfig
rank: 14
---

The keyboard layout for the graphical desktop, for example `us`, `de`, `fr` or `nl`. Give several separated by commas (like `us,de`) to switch between them; the switching key goes in `services.xserver.xkb.options`. The default is US English. Many Wayland desktops also read this setting. A wrong layout means keys produce different characters than printed, which can make typing your password at the graphical login confusing. The text console uses `console.keyMap` instead.

```nix
services.xserver.xkb.layout = "us,de";
```
