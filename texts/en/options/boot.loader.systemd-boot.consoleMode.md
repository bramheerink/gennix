---
option: boot.loader.systemd-boot.consoleMode
related: boot.loader.systemd-boot.enable, boot.loader.timeout
rank: 7
---

The screen resolution, or text size, of the systemd-boot menu. The default `"keep"` uses whatever the firmware has already set. `"max"` picks the highest resolution, which gives small text on large screens, and `"auto"` lets systemd-boot choose. `"0"` is the classic 80x25 text mode, and `"5"` is meant for the Steam Deck's rotated screen. Change it if the menu looks squashed, tiny, or cut off. A mode your firmware does not support can make the menu unreadable, but it does not affect the system that boots afterwards.

```nix
boot.loader.systemd-boot.consoleMode = "max";
```
