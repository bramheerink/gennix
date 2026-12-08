---
option: services.immich.enable
related: services.immich.mediaLocation, services.immich.openFirewall, services.immich.host, services.immich.port
rank: 2
---

Immich is a self-hosted photo and video library, similar to Google Photos, with phone apps that back up your pictures automatically. Enabling it runs the Immich server and, by default, also sets up a PostgreSQL database and a Redis cache for it on this machine. The web interface listens on port 2283, only on the machine itself unless you change `services.immich.host`, and the firewall stays closed unless you set `services.immich.openFirewall`. Leave it off if you do not want to host your own photo service.

```nix
services.immich.enable = true;
```
