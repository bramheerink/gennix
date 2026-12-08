---
option: services.prometheus.exporters
related: services.prometheus.exporters.node.enable, services.prometheus.enable, services.grafana.enable
rank: 2
---

The group of Prometheus exporters: small services that publish measurements, such as CPU load, disk usage or database statistics, on a web address so a monitoring server (Prometheus, VictoriaMetrics, Grafana Agent) can collect them. Each exporter has its own entry here, for example `node` for general system metrics. Nothing in this group is enabled by default. You only need it if you run, or plan to run, a monitoring setup.

```nix
services.prometheus.exporters.node.enable = true;
```
