---
option: services.syncthing.openDefaultPorts
related: services.syncthing.enable, services.syncthing.guiAddress
rank: 2
---

Opens the standard Syncthing ports in the firewall: 22000 (TCP and UDP) for file transfers and 21027 (UDP) for finding other devices on your local network. Without it, Syncthing still works through relay servers, but syncing is slower and devices on your LAN may not discover each other. It does not open the web interface port. If several users each run their own Syncthing on this machine, leave this off and open separate ports manually.

```nix
services.syncthing.openDefaultPorts = true;
```
