---
option: services.tailscale.enable
related: services.tailscale.useRoutingFeatures, services.tailscale.openFirewall, services.tailscale.authKeyFile, services.tailscale.extraUpFlags
rank: 11
---

Tailscale creates a private, encrypted network between your own devices (laptop, phone, servers) wherever they are, without configuring routers or port forwarding. Enabling it runs the Tailscale background service; you then log in once with `sudo tailscale up`, or automatically via `services.tailscale.authKeyFile`. Afterwards your devices reach each other by Tailscale address or name. It needs a Tailscale account or a self-hosted control server such as Headscale.

```nix
services.tailscale.enable = true;
```
