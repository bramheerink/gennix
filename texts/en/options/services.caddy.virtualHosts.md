---
option: services.caddy.virtualHosts
related: services.caddy.enable, services.caddy.email, networking.firewall.allowedTCPPorts
rank: 2
---

The websites Caddy serves, one entry per domain name or address. Caddy is a web server that gets HTTPS certificates automatically. For each site you write a few lines of Caddy configuration, such as serving a folder of files or forwarding traffic to an app running on a local port. Left empty, Caddy has no sites. You also need `services.caddy.enable` and must open ports 80 and 443 in the firewall for visitors to reach it.

```nix
services.caddy.virtualHosts."example.com".extraConfig = "reverse_proxy localhost:3000";
```
