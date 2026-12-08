---
option: networking.useDHCP
related: networking.interfaces.<name>.useDHCP, networking.networkmanager.enable, networking.useNetworkd
rank: 20
---

DHCP is how a computer asks the router for an IP address automatically. With this on (the default), every network interface that has no fixed IPv4 address you typed in yourself will request one from the network. Most home users never need to touch it. If you use NetworkManager, it handles connections on its own, so this setting matters less. Turn it off only when you assign every address by hand or let another tool manage the network; otherwise the machine can come up with no network connection at all.

```nix
networking.useDHCP = false;
```
