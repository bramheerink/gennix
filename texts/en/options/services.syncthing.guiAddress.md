---
option: services.syncthing.guiAddress
related: services.syncthing.enable, networking.firewall.allowedTCPPorts
rank: 2
---

The address and port of Syncthing's web interface, where you add devices and folders. The default `127.0.0.1:8384` means only this machine can open it, which is the safe choice. Change it to `0.0.0.0:8384` to reach it from other computers, for example on a headless server, but then set a GUI password first, since anyone on the network could otherwise control your Syncthing. You may also need to open the port in the firewall.

```nix
services.syncthing.guiAddress = "0.0.0.0:8384";
```
