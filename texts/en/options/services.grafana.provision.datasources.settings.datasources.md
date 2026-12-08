---
option: services.grafana.provision.datasources.settings.datasources
related: services.grafana.enable, services.grafana.provision.dashboards.settings.providers, services.prometheus.enable
rank: 2
---

The data sources Grafana connects to, defined in your configuration instead of added in the web interface. Each entry gives a name, a type such as `prometheus` or `loki` and the address of that service. Left empty, Grafana starts with no provisioned data sources and you add them by hand. Avoid writing passwords directly here, because they would end up readable in the Nix store. Only matters when `services.grafana.enable` is on.

```nix
services.grafana.provision.datasources.settings.datasources = [ { name = "Prometheus"; type = "prometheus"; url = "http://localhost:9090"; } ];
```
