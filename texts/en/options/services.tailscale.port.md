---
option: services.tailscale.port
related: services.tailscale.openFirewall, services.tailscale.enable
rank: 3
---

The UDP port Tailscale listens on for direct encrypted connections from your other devices. The default 41641 is Tailscale's standard port; `0` lets it pick a random one each time. Change it only if another program already uses that port or your network requires a specific one. When `services.tailscale.openFirewall` is on, the firewall follows this setting automatically.

```nix
services.tailscale.port = 41641;
```
