---
option: services.grafana.settings.server.http_port
related: services.grafana.enable, networking.firewall.allowedTCPPorts
rank: 2
---

The network port where Grafana's web interface listens; you open it in a browser at `http://localhost:3000` with the default. Change it if another program already uses port 3000. To reach Grafana from other computers, the port must also be allowed through the firewall and Grafana must listen on a network address, not only on the local machine. Usually people put a web server with HTTPS in front instead.

```nix
services.grafana.settings.server.http_port = 3001;
```
