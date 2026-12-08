---
option: services.tailscale.useRoutingFeatures
related: services.tailscale.extraSetFlags, services.tailscale.extraUpFlags, networking.firewall.checkReversePath
rank: 5
---

Prepares the system for Tailscale's routing features. Use `server` (or `both`) if this machine will be an exit node or subnet router that forwards traffic for other devices; this enables IP forwarding. Use `client` (or `both`) if this machine will send its traffic through another exit node; this loosens reverse path filtering in the firewall so return traffic is not dropped. The default `none` is right for plain device-to-device access. You still need the matching `tailscale up` flags.

```nix
services.tailscale.useRoutingFeatures = "client";
```
