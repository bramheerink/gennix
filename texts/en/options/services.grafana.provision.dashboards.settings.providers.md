---
option: services.grafana.provision.dashboards.settings.providers
related: services.grafana.enable, services.grafana.provision.datasources.settings.datasources
rank: 2
---

Tells Grafana where to load dashboards from files, so your dashboards are defined in your configuration instead of created by clicking. Each provider points to a folder of dashboard JSON files and gives it a name. Left empty, Grafana loads no dashboards from files and you create them in the web interface. Cannot be combined with `services.grafana.provision.dashboards.path`. Only matters when `services.grafana.enable` is on.

```nix
services.grafana.provision.dashboards.settings.providers = [ { name = "default"; options.path = "/etc/grafana-dashboards"; } ];
```
