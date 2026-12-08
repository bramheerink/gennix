---
option: services.openssh.openFirewall
related: services.openssh.ports, networking.firewall.enable, services.tailscale.enable
rank: 2
---

Automatically opens the SSH ports (port 22 unless you changed `services.openssh.ports`) in the NixOS firewall, so other computers can connect. It is on by default, which is usually what you want when you enable SSH. Turn it off if SSH should only be reachable through a VPN such as Tailscale, or if you manage firewall rules yourself. With it off and no other rule, remote SSH logins will simply time out.

```nix
services.openssh.openFirewall = false;
```
