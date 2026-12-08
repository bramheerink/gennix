---
option: services.immich.settings.server.externalDomain
related: services.immich.enable, services.nginx.virtualHosts
rank: 2
---

The public web address Immich puts in front of share links, including `http://` or `https://`. When you share an album or photo with someone, the link is built from this address. Left empty (the default), Immich uses whatever address you were using in the browser, which is fine if you only use it at home. Set it when people outside your network reach Immich through a domain name, so shared links point to the right place.

```nix
services.immich.settings.server.externalDomain = "https://photos.example.com";
```
