---
option: services.nginx.virtualHosts.<name>.locations.<name>.proxyPass
related: services.nginx.recommendedProxySettings, services.nginx.virtualHosts.<name>.locations.<name>.proxyWebsockets, services.nginx.virtualHosts.<name>.enableACME
rank: 4
---

Forwards requests for this URL path to another service, usually an app running on the same machine, such as `http://127.0.0.1:2283`. This is how you put a self-hosted app behind nginx so it is reachable under a normal domain name, often with HTTPS. If `services.nginx.recommendedProxySettings` is on, the standard forwarding headers are added automatically. Left unset, nginx does not proxy this path and serves files or returns errors instead.

```nix
services.nginx.virtualHosts."photos.example.com".locations."/".proxyPass = "http://127.0.0.1:2283";
```
