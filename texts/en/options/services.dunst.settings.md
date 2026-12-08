---
option: services.dunst.settings
related: services.dunst.enable
rank: 2
---

The look and behavior of Dunst notifications, such as font, colors, position on screen, size and how long messages stay visible. The settings follow Dunst's own configuration file layout, grouped in sections like `global` and urgency levels, and are written to a system-wide config file. Left empty, Dunst uses its built-in defaults, which work fine. Only matters when `services.dunst.enable` is on.

```nix
services.dunst.settings.global.font = "Monospace 10";
```
