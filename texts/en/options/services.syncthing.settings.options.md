---
option: services.syncthing.settings.options
related: services.syncthing.settings.devices, services.syncthing.settings.folders
rank: 2
---

Global Syncthing settings, the same ones found under Actions, Settings in the web interface, such as `urAccepted` (anonymous usage reporting), `relaysEnabled` or `localAnnounceEnabled`. Names follow Syncthing's own configuration. Left empty, Syncthing's defaults apply and you can change things in the web interface. Values set here are reapplied whenever the service starts, overriding changes made in the interface.

```nix
services.syncthing.settings.options.urAccepted = -1;
```
