---
option: services.nginx.recommendedOptimisation
related: services.nginx.enable, services.nginx.recommendedGzipSettings, services.nginx.recommendedTlsSettings
rank: 2
---

Adds a small set of standard performance settings to nginx: efficient file sending (`sendfile`), TCP tweaks that send data in fewer packets, and a 65-second keep-alive so browsers can reuse connections. These are common, safe choices for most servers. Left off, nginx uses its built-in defaults, which work but are slightly less efficient. Turning it on is a low-risk improvement.

```nix
services.nginx.recommendedOptimisation = true;
```
