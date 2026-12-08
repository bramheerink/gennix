---
option: services.grafana.provision.datasources.settings.apiVersion
related: services.grafana.provision.datasources.settings.datasources, services.grafana.enable
rank: 2
---

The version number of the file format Grafana uses for data sources defined in your configuration. Grafana currently only uses version `1`, the default. There is no reason to change it; it exists because the format includes this field. Setting a different number would make Grafana reject or misread the data source definitions you provide, so leave it at the default. Only matters when you define data sources in `services.grafana.provision.datasources.settings`.

```nix
services.grafana.provision.datasources.settings.apiVersion = 1;
```
