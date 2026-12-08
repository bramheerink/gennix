---
option: services.nginx.virtualHosts.<name>.locations.<name>.extraConfig
related: services.nginx.virtualHosts.<name>.locations.<name>.proxyPass, services.nginx.virtualHosts.<name>.extraConfig
rank: 3
---

Raw nginx configuration lines added at the end of one location block, meaning one URL path within a site such as `/` or `/api/`. Use it for path-specific settings without a NixOS option, like a larger upload limit or extra headers only for that path. Left empty, nothing extra is added. The text is used exactly as written, so a syntax error makes the nginx configuration invalid and the web server will refuse to start or reload.

```nix
services.nginx.virtualHosts."example.com".locations."/".extraConfig = "client_max_body_size 100M;";
```
