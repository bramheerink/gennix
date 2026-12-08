---
option: services.grafana.settings.users.default_theme
related: services.grafana.enable, services.grafana.settings.server.root_url
rank: 2
---

The color theme Grafana shows to users who have not picked one themselves. The default is `dark`. Choose `light` for a white interface, or `system` to follow each visitor's operating system or browser preference. This is purely cosmetic: it changes nothing about your data or dashboards, and individual users can still override it in their own profile settings inside Grafana.

```nix
services.grafana.settings.users.default_theme = "system";
```
