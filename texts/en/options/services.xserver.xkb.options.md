---
option: services.xserver.xkb.options
related: services.xserver.xkb.layout, services.xserver.xkb.variant, services.xserver.enableCtrlAltBackspace
rank: 14
---

Extra keyboard behaviors for the graphical desktop, separated by commas. Common ones: `grp:alt_shift_toggle` to switch between layouts with Alt+Shift, `caps:escape` to make Caps Lock act as Escape, `compose:ralt` to use right Alt as a compose key for accented letters. The default is `terminate:ctrl_alt_bksp`, but Ctrl+Alt+Backspace only actually kills the X server if you also turn on `services.xserver.enableCtrlAltBackspace`, which is off by default. Setting this option replaces the default value. A misspelled option name makes the system build fail.

```nix
services.xserver.xkb.options = "grp:alt_shift_toggle,caps:escape";
```
