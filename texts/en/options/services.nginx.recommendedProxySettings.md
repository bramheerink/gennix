---
option: services.nginx.recommendedProxySettings
related: services.nginx.virtualHosts.<name>.locations.<name>.proxyPass, services.nginx.proxyTimeout, services.nginx.enable
rank: 2
---

When nginx forwards requests to another service (reverse proxying with `proxyPass`), this adds the usual headers that tell the backend the original visitor's address, host name and whether HTTPS was used, plus sensible timeouts. Most self-hosted apps need these headers to build correct links and log real client addresses. Left off, proxied apps may see every request as coming from nginx itself, or produce wrong redirects. Strongly recommended whenever you use nginx as a reverse proxy.

```nix
services.nginx.recommendedProxySettings = true;
```
