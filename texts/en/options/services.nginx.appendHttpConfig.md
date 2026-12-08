---
option: services.nginx.appendHttpConfig
related: services.nginx.enable, services.nginx.virtualHosts.<name>.extraConfig
rank: 4
---

Raw nginx configuration lines added at the end of the main `http` block that NixOS generates. This is an escape hatch for nginx features that have no NixOS option, such as custom log formats or rate-limit zones that every website on the server should share. Left empty, nothing extra is added. The text is passed to nginx as-is, so a typo will make the nginx configuration invalid and the web server will fail to start or reload.

```nix
services.nginx.appendHttpConfig = "limit_req_zone $binary_remote_addr zone=one:10m rate=10r/s;";
```
