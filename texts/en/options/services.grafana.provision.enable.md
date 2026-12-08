---
option: services.grafana.provision.enable
related: services.grafana.provision.datasources.settings.datasources, services.grafana.provision.dashboards.settings.providers, services.grafana.enable
rank: 2
---

Meant to switch on Grafana provisioning: setting up data sources and dashboards from your NixOS configuration instead of creating them in the web interface. In NixOS 26.11 this switch has no effect: whatever you put in the provision options for data sources, dashboards or alerting is applied whether it is on or off. Setting it to `true` does no harm and documents your intent. Leave the actual definitions in the related provision options. Only matters when `services.grafana.enable` is on.

```nix
services.grafana.provision.enable = true;
```
