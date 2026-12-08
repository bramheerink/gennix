---
option: services.nginx.virtualHosts.<name>.locations.<name>.proxyWebsockets
related: services.nginx.virtualHosts.<name>.locations.<name>.proxyPass, services.nginx.recommendedProxySettings
rank: 4
---

Lets live two-way connections (WebSockets) pass through nginx to the proxied app. Many modern web apps use these for real-time updates, chat or terminals in the browser, including Home Assistant, Immich and Jellyfin. Left off, such apps may load but then show connection errors or stop updating. Turn it on together with `proxyPass` when the app's documentation mentions WebSockets; it does no harm for apps that do not use them.

```nix
services.nginx.virtualHosts."photos.example.com".locations."/".proxyWebsockets = true;
```
