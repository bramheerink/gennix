---
option: networking.proxy.noProxy
related: networking.proxy.default
rank: 5
---

Addresses that should be contacted directly instead of through the proxy set in `networking.proxy.default`. It sets the `no_proxy` variable, a comma-separated list of hosts, domains or addresses, such as `localhost`, `127.0.0.1` and your internal domain. If you leave it empty while a proxy is set, NixOS uses `127.0.0.1,localhost`. Add internal servers here when they cannot be reached through the proxy.

```nix
networking.proxy.noProxy = "127.0.0.1,localhost,.internal.example.com";
```
