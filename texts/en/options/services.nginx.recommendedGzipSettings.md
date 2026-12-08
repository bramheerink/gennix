---
option: services.nginx.recommendedGzipSettings
related: services.nginx.enable, services.nginx.recommendedOptimisation
rank: 2
---

Turns on a ready-made set of gzip compression settings for nginx, so text-based content such as HTML, CSS, JavaScript and JSON is compressed before it is sent to browsers. Pages then load faster and use less bandwidth, at the cost of a little CPU time. It also serves pre-compressed `.gz` files when they exist. Left off, nginx sends files uncompressed. There is little reason not to enable it on a typical web server.

```nix
services.nginx.recommendedGzipSettings = true;
```
