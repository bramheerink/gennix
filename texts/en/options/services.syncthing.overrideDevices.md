---
option: services.syncthing.overrideDevices
related: services.syncthing.settings.devices, services.syncthing.overrideFolders
rank: 2
---

When on (the default), the list of trusted devices is fully controlled by your NixOS configuration: devices you added by clicking in the web interface are removed again when the service restarts. Turn it off if you prefer to add devices through the web interface and want them to stay. Keeping it on makes your setup reproducible, but means every device must be listed in `services.syncthing.settings.devices`.

```nix
services.syncthing.overrideDevices = false;
```
