---
option: services.nginx.virtualHosts.<name>.serverName
related: services.nginx.virtualHosts.<name>.serverAliases, services.nginx.virtualHosts
rank: 2
---

The domain name this site answers to. By default it is the name you gave the entry under `virtualHosts`, so `virtualHosts."example.com"` already answers to `example.com`. Set it only when you want the entry's name to differ from the real domain, for example to keep a short label like `blog` in your configuration. Extra names, such as `www.example.com`, go in `serverAliases`.

```nix
services.nginx.virtualHosts.blog.serverName = "blog.example.com";
```
