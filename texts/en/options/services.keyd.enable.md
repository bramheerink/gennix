---
option: services.keyd.enable
related: services.keyd.keyboards.<name>.settings, services.keyd.keyboards.<name>.ids
rank: 3
---

keyd is a background service that remaps keys at a low level, so the change works everywhere: in the console, on X11 and on Wayland desktops. A typical use is making Caps Lock act as Escape when tapped and Control when held. Enabling it starts the keyd service; the actual remapping is configured per keyboard under `services.keyd.keyboards`. With no keyboards configured, nothing changes. Leave it off if your desktop's own keyboard settings already do what you need.

```nix
services.keyd.enable = true;
```
