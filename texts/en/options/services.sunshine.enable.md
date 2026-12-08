---
option: services.sunshine.enable
related: services.sunshine.openFirewall, services.sunshine.capSysAdmin, services.sunshine.settings, services.sunshine.autoStart
rank: 3
---

Sunshine streams your desktop and games from this computer to other devices running the Moonlight app, such as a laptop, TV or phone, similar to Nvidia GameStream or Steam Remote Play. It runs inside your graphical session after login and has a web interface for pairing devices on port 47990. Other devices can only connect if you open the ports with `services.sunshine.openFirewall`. On Wayland, screen capture may also need `services.sunshine.capSysAdmin`.

```nix
services.sunshine.enable = true;
```
