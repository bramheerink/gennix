---
option: services.tailscale.openFirewall
related: services.tailscale.port, networking.firewall.trustedInterfaces
rank: 3
---

Opens the UDP port Tailscale uses for direct connections (41641 by default, see `services.tailscale.port`) in the NixOS firewall. Tailscale works without it by relaying traffic through its servers, but direct peer-to-peer connections are faster and have lower latency. Turning it on is usually harmless, because only encrypted Tailscale traffic arrives on that port. It does not open any other services to your Tailscale network.

```nix
services.tailscale.openFirewall = true;
```
