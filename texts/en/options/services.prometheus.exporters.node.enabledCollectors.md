---
option: services.prometheus.exporters.node.enabledCollectors
related: services.prometheus.exporters.node.enable, services.prometheus.exporters.node.disabledCollectors
rank: 5
---

Extra measurement modules (collectors) for the node exporter, added on top of the ones it runs by default. For example `systemd` reports the state of system services, and `processes` reports process counts. Left empty, you get the standard set, which covers CPU, memory, disks and network. A misspelled collector name will stop the exporter from starting. Turn on more collectors only for data you actually plan to graph.

```nix
services.prometheus.exporters.node.enabledCollectors = [ "systemd" ];
```
