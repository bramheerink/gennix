---
option: networking.interfaces.<name>.useDHCP
related: networking.useDHCP, networking.interfaces.<name>.ipv4.addresses, networking.networkmanager.enable
rank: 6
---

Whether this network interface gets its address automatically from a DHCP server, usually your router. The default `null` follows `networking.useDHCP`: DHCP is used if that is on and you did not give the interface a fixed IPv4 address, and not used otherwise. Set `true` or `false` to force it for this one interface. When NetworkManager is enabled it turns off NixOS's own DHCP and handles this itself. Turning DHCP off on your only network connection without setting a fixed address leaves the machine offline, which on a remote server means losing access.

```nix
networking.interfaces.eth0.useDHCP = true;
```
