---
option: boot.plymouth.enable
related: boot.kernelParams
rank: 6
---

Shows a graphical splash screen with a logo or animation while the system boots, instead of scrolling text messages. Off by default, so you see the plain boot log. It is purely cosmetic, and it can also show a nicer password prompt for encrypted disks. Many people combine it with `quiet` in `boot.kernelParams` to hide remaining messages. On some graphics hardware the splash can hang or hide error messages, which makes boot problems harder to diagnose; press Escape during boot to see the text log.

```nix
boot.plymouth.enable = true;
```
