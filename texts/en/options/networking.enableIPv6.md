---
option: networking.enableIPv6
related: networking.interfaces.<name>.ipv6.addresses, networking.networkmanager.enable
rank: 2
---

Turns support for IPv6, the newer internet addressing system, on or off. It is on by default, and most home and mobile networks now use it alongside the older IPv4. Leave it on unless you have a specific reason, such as troubleshooting a network where broken IPv6 causes slow or failing connections. Turning it off means the machine cannot reach IPv6-only services and ignores IPv6 addresses your router hands out.

```nix
networking.enableIPv6 = false;
```
