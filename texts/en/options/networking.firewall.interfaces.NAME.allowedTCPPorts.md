---
option: networking.firewall.interfaces.<name>.allowedTCPPorts
related: networking.firewall.allowedTCPPorts, networking.firewall.enable
rank: 5
---

TCP ports opened in the firewall only on one network interface, such as a VPN (`wg0`), a home LAN port (`eth0`), or a Tailscale interface. This lets you share a service with trusted networks without exposing it everywhere, for example a file server reachable over the VPN but not over public Wi-Fi. Empty by default. Interface names differ per machine; check them with `ip link`. If the name is wrong, the port simply stays closed.

```nix
networking.firewall.interfaces."wg0".allowedTCPPorts = [ 8080 ];
```
