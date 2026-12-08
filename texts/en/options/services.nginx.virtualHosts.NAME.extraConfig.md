---
option: services.nginx.virtualHosts.<name>.extraConfig
related: services.nginx.virtualHosts.<name>.locations.<name>.extraConfig, services.nginx.appendHttpConfig
rank: 4
---

Raw nginx configuration lines added at the end of this site's `server` block, for settings that have no NixOS option, such as a larger upload limit (`client_max_body_size`) or extra security headers. Left empty, nothing extra is added. The text is copied into the nginx config exactly as written, so a missing semicolon or misspelled directive makes the configuration invalid and nginx will refuse to start or reload.

```nix
services.nginx.virtualHosts."example.com".extraConfig = "client_max_body_size 512M;";
```
