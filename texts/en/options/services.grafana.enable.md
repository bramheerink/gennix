---
option: services.grafana.enable
related: services.grafana.settings.security.secret_key, services.grafana.settings.server.http_port, services.grafana.provision.datasources.settings.datasources, services.prometheus.enable
rank: 2
---

Runs Grafana, a web app for dashboards and graphs about your systems, typically showing data from Prometheus, Loki or databases. By default it is reachable on port 3000 of the machine itself. NixOS requires you to set `services.grafana.settings.security.secret_key` before it will build. Leave it off unless you want to set up monitoring dashboards.

```nix
services.grafana.enable = true;
```
