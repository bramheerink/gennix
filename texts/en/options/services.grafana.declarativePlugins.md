---
option: services.grafana.declarativePlugins
related: services.grafana.enable
rank: 2
---

Lets you choose the Grafana plugins from your NixOS configuration instead of installing them inside Grafana. Left unset, you manage plugins manually as usual. Once you set a list, only those plugins are available and manual installation is blocked. This also removes apps Grafana normally ships, such as the Drilldown apps, unless you include them in the list. Only matters when `services.grafana.enable` is on.

```nix
services.grafana.declarativePlugins = with pkgs.grafanaPlugins; [ grafana-piechart-panel ];
```
