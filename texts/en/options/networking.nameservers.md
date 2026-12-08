---
option: networking.nameservers
related: networking.hosts, networking.networkmanager.enable, services.resolved.enable
rank: 6
---

The DNS servers this machine uses to turn names like `nixos.org` into IP addresses. By default the list is empty and the servers are taken from your network, usually your router, through DHCP. Set them if you want a specific provider such as `1.1.1.1` or `9.9.9.9`, or your own DNS server. Depending on your network setup, servers learned from DHCP may still be used too. A wrong address here means websites and updates stop resolving by name.

```nix
networking.nameservers = [ "1.1.1.1" "9.9.9.9" ];
```
