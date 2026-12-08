---
option: services.nginx.recommendedTlsSettings
related: services.nginx.virtualHosts.<name>.enableACME, services.nginx.virtualHosts.<name>.forceSSL, services.nginx.enable
rank: 2
---

Applies a curated set of HTTPS (TLS) settings to nginx: modern key exchange methods, letting clients pick the fastest safe cipher, and session caching so returning visitors connect faster. It only matters for sites served over HTTPS, for example with `enableACME` and `forceSSL`. Left off, nginx uses its own defaults, which work but are less tuned. Turning it on is a sensible, low-risk choice for any public HTTPS site.

```nix
services.nginx.recommendedTlsSettings = true;
```
