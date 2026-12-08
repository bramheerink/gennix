---
option: services.syncthing.settings.devices
related: services.syncthing.settings.folders, services.syncthing.overrideDevices
rank: 2
---

The other devices Syncthing should trust and sync with, each identified by a name and its long device ID (shown in Syncthing on that device under Actions, Show ID). Folders refer to these names to decide what is shared with whom. Left empty, you add devices through the web interface, but with `overrideDevices` on (the default) those are removed again on restart, so either list them here or turn that option off.

```nix
services.syncthing.settings.devices.laptop.id = "ABCDEFG-HIJKLMN-OPQRSTU-VWXYZ12-3456789-ABCDEFG-HIJKLMN-OPQRSTU";
```
