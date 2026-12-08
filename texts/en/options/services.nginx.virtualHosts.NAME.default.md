---
option: services.nginx.virtualHosts.<name>.default
related: services.nginx.virtualHosts, services.nginx.virtualHosts.<name>.serverName
rank: 2
---

Marks this site as the fallback that nginx serves when a request arrives for a domain name it does not recognize, or for the plain IP address of the machine. Only one site per address and port should be the default. Left off on every site, nginx picks the first one it finds, which can surprise you by showing the wrong site. Set it on the site you want people to see when they visit the bare IP address.

```nix
services.nginx.virtualHosts."example.com".default = true;
```
