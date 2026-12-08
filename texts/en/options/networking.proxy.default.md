---
option: networking.proxy.default
related: networking.proxy.noProxy, networking.proxy.httpProxy, networking.proxy.httpsProxy
rank: 5
---

A proxy server that all programs should use for web and file transfer traffic, typically needed on corporate or school networks. Setting it fills in the HTTP, HTTPS, FTP and rsync proxy settings at once, as environment variables like `http_proxy`. Empty by default, meaning a direct connection. Programs that ignore these variables are not affected. If the proxy address is wrong or unreachable, downloads, updates and browsing through those programs will fail.

```nix
networking.proxy.default = "http://proxy.example.com:8080/";
```
