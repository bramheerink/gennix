---
option: services.nginx.virtualHosts.<name>.listen
related: services.nginx.virtualHosts.<name>.listenAddresses, services.nginx.virtualHosts.<name>.forceSSL
rank: 3
---

Explicit addresses and ports this site listens on, each with an `addr`, optional `port` and optional `ssl` flag. Normally you leave this empty and NixOS picks ports 80 and 443 on all addresses based on your HTTPS settings. Set it when the site must only be reachable on one network address, or on a non-standard port. Setting it overrides the automatic choices of `addSSL` and `onlySSL`, so an incomplete list can make the site unreachable on ports you expected.

```nix
services.nginx.virtualHosts."example.com".listen = [ { addr = "192.168.1.5"; port = 8080; } ];
```
