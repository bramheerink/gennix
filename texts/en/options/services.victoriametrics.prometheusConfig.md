---
option: services.victoriametrics.prometheusConfig
related: services.victoriametrics.enable, services.prometheus.exporters.node.enable, services.grafana.enable
rank: 2
---

A list of places VictoriaMetrics should collect measurements from, written in the same format as a Prometheus configuration. Each entry under `scrape_configs` names a job and the addresses to fetch metrics from, for example a node exporter on `localhost:9100`. Left empty, VictoriaMetrics only stores data that is pushed to it. Requires `services.victoriametrics.enable`. A malformed entry stops collection for that job or prevents the service from starting.

```nix
services.victoriametrics.prometheusConfig.scrape_configs = [ { job_name = "node"; static_configs = [ { targets = [ "localhost:9100" ]; } ]; } ];
```
