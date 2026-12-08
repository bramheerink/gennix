---
option: hardware.bluetooth.powerOnBoot
related: hardware.bluetooth.enable, services.blueman.enable
rank: 7
---

Whether the Bluetooth adapter is switched on automatically when the computer starts. The default `true` means paired devices like a keyboard or headphones can reconnect right away. Set it to `false` if you rarely use Bluetooth and want to save battery or keep the radio off until you turn it on yourself from the desktop settings. Only matters when `hardware.bluetooth.enable` is on.

```nix
hardware.bluetooth.powerOnBoot = false;
```
