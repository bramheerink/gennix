---
option: services.grafana.settings.security.secret_key
related: services.grafana.enable
rank: 2
---

A secret that Grafana uses to encrypt stored data source passwords and similar secrets. NixOS has no default and refuses to build with Grafana enabled until you set it. Use a long random string, for example from `openssl rand -hex 32`. Writing it directly in your configuration puts it in the world-readable Nix store, so it is better to store it in a file and reference it with `$__file{...}`. Changing it later makes saved data source passwords unreadable until re-entered.

```nix
services.grafana.settings.security.secret_key = "$__file{/var/lib/grafana/secret_key}";
```
