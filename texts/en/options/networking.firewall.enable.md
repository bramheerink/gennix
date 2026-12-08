---
option: networking.firewall.enable
related: networking.firewall.allowedTCPPorts, networking.firewall.allowedUDPPorts, networking.nftables.enable
rank: 10
---

Turns on the built-in firewall, which blocks incoming network connections to this machine unless a port is explicitly opened. It is on by default and should stay on, especially on laptops that join public Wi-Fi. Services enabled through NixOS often open their own ports; others you open with `networking.firewall.allowedTCPPorts`. Turning the firewall off exposes every listening program to the network. Changing firewall rules on a machine you reach remotely can cut off your own connection if you get them wrong.

```nix
networking.firewall.enable = true;
```
