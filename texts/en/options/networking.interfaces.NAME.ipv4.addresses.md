---
option: networking.interfaces.<name>.ipv4.addresses
related: networking.defaultGateway, networking.nameservers, networking.interfaces.<name>.useDHCP
rank: 2
---

Fixed IPv4 addresses for a network interface, used instead of getting an address automatically through DHCP. Each entry gives an address and a prefix length, such as `192.168.1.50` with `24`. This is typical for servers that must always have the same address. Empty by default. You usually also set `networking.defaultGateway` and `networking.nameservers`. If NetworkManager is enabled it normally manages addresses instead. A wrong address on a remote machine can leave you unable to reach it.

```nix
networking.interfaces.eth0.ipv4.addresses = [ { address = "192.168.1.50"; prefixLength = 24; } ];
```
