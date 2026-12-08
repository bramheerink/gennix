---
option: networking.firewall.allowedUDPPorts
related: networking.firewall.allowedTCPPorts, networking.firewall.enable
rank: 14
---

UDP ports on which this machine accepts incoming traffic through the firewall. UDP is used by things like game servers, WireGuard VPNs, DNS servers and some media streaming. Empty by default, so incoming UDP traffic is blocked unless an enabled service opens its port itself. Add a port number when a program's documentation says it needs a UDP port open. Each open port exposes that service to the network, so keep the list short.

```nix
networking.firewall.allowedUDPPorts = [ 51820 ];
```
