---
option: services.grafana.settings.server.root_url
related: services.grafana.enable, services.grafana.settings.server.domain, services.grafana.settings.server.http_port, services.nginx.virtualHosts
rank: 2
---

The full web address people type to reach Grafana, the dashboard and graphing tool. Grafana uses it to build links and redirect addresses. By default it is assembled from the protocol, domain and port settings, which is fine when you open Grafana directly on its own port. Change it when Grafana sits behind a reverse proxy such as nginx, especially under a subpath like `/grafana/`, or when you log in through Google or GitHub, because those services send you back to this address. A wrong value causes broken links or failed logins.

```nix
services.grafana.settings.server.root_url = "https://example.com/grafana/";
```
