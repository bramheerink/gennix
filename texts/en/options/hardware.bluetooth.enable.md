---
option: hardware.bluetooth.enable
related: hardware.bluetooth.powerOnBoot, services.blueman.enable, services.pipewire.enable
rank: 9
---

Turns on Bluetooth support, so you can connect headphones, keyboards, mice and other wireless devices. It installs and starts the BlueZ Bluetooth service. Off by default, so Bluetooth hardware is not used. Most desktop environments like GNOME and KDE have their own Bluetooth settings that work once this is on; on lighter setups, `services.blueman.enable` adds a pairing tool. For Bluetooth headphones you also need a working sound server such as PipeWire.

```nix
hardware.bluetooth.enable = true;
```
