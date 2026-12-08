---
option: services.prometheus.exporters.node.enable
related: services.prometheus.exporters.node.enabledCollectors, services.prometheus.exporters.node.openFirewall, services.prometheus.enable, services.grafana.enable
rank: 2
---

Runs the Prometheus node exporter, which publishes general system measurements (CPU, memory, disk space, network traffic, temperatures) on port 9100 for a monitoring server to collect. It is the standard starting point for monitoring a Linux machine with Prometheus and Grafana. The port is not opened in the firewall unless you set `services.prometheus.exporters.node.openFirewall`. Leave it off if you have no monitoring server.

```nix
services.prometheus.exporters.node.enable = true;
```
