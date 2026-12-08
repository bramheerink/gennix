---
option: services.jellyfin.enable
related: services.jellyfin.openFirewall, services.jellyfin.user, services.jellyfin.dataDir
rank: 7
---

Jellyfin is a media server: it organizes your movies, TV shows and music and streams them to browsers, TVs and phone apps. Enabling it runs Jellyfin as a background service with its own `jellyfin` user; you finish setup in its web interface on port 8096. Other devices on your network can only reach it if the firewall allows it, which `services.jellyfin.openFirewall` does. Make sure the `jellyfin` user can read your media folders. Leave it off if you do not want to host media.

```nix
services.jellyfin.enable = true;
```
