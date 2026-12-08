---
option: services.nginx.virtualHosts
related: services.nginx.virtualHosts.<name>.enableACME, services.nginx.virtualHosts.<name>.forceSSL, services.nginx.virtualHosts.<name>.locations.<name>.proxyPass, services.nginx.virtualHosts.<name>.serverName
rank: 30
---

The list of websites nginx serves, one entry per domain name (a virtual host). Each entry can point to a folder of files, forward requests to another service, request a free HTTPS certificate, and so on. By default only a `localhost` entry exists. You add one entry per site, for example `"cloud.example.com"`. This is where most of your nginx setup happens; the related per-site options below describe what you can put inside each entry.

```nix
services.nginx.virtualHosts."example.com".root = "/var/www/example";
```
