---
option: networking.interfaces.<name>.ipv6.addresses
related: networking.interfaces.<name>.ipv4.addresses, networking.defaultGateway6, networking.enableIPv6
rank: 2
---

Fixed IPv6 addresses for a network interface, used alongside or instead of addresses obtained automatically. Each entry gives an address and prefix length, such as `2001:db8::50` with `64`. Most home users never need this, because IPv6 addresses are usually assigned automatically by the router. It is mostly for servers or hosting providers that give you a fixed IPv6 address. Empty by default. A wrong address can make a remote server unreachable over IPv6.

```nix
networking.interfaces.eth0.ipv6.addresses = [ { address = "2001:db8::50"; prefixLength = 64; } ];
```
