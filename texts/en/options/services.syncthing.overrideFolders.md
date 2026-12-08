---
option: services.syncthing.overrideFolders
related: services.syncthing.settings.folders, services.syncthing.overrideDevices
rank: 2
---

When on, the list of synced folders is fully controlled by your NixOS configuration: folders you added in the web interface are removed again when the service restarts. It is on by default, unless some device is set to accept shared folders automatically. Turn it off if you want to manage folders by clicking in the web interface and have them persist. Keep it on for a fully declarative setup in `services.syncthing.settings.folders`.

```nix
services.syncthing.overrideFolders = false;
```
