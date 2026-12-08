---
option: services.nginx.virtualHosts.<name>.forceSSL
related: services.nginx.virtualHosts.<name>.enableACME, services.nginx.recommendedTlsSettings
rank: 4
---

Redirects every plain HTTP visit to this site to the secure HTTPS version, so visitors always use an encrypted connection. It needs a certificate, usually obtained with `enableACME` on the same site. With it on, nginx listens on ports 80 and 443 for this site. Left off, the site is served over plain HTTP only, unless you configure HTTPS another way. Turning it on without any certificate makes the build fail or the site unreachable over HTTPS.

```nix
services.nginx.virtualHosts."example.com".forceSSL = true;
```
