---
option: services.nginx.enable
related: services.nginx.virtualHosts, services.nginx.recommendedProxySettings, services.nginx.recommendedTlsSettings, networking.firewall.allowedTCPPorts
rank: 4
---

Runs nginx, a widely used web server. You use it to serve websites or, very often, as a reverse proxy in front of other self-hosted services so they are reachable under a domain name with HTTPS. The sites themselves are defined under `services.nginx.virtualHosts`. Enabling it does not open the firewall: add ports 80 and 443 to `networking.firewall.allowedTCPPorts` if other machines should reach it. The `recommended...Settings` options are sensible defaults worth turning on.

```nix
services.nginx.enable = true;
```
