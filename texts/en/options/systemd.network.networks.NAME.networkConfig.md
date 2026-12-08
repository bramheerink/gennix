---
option: systemd.network.networks.<name>.networkConfig
related: systemd.network.networks.<name>.matchConfig, systemd.network.networks.<name>.routes, systemd.network.enable, networking.useNetworkd
rank: 9
---

The main network settings for an interface managed by systemd-networkd: whether to use DHCP, fixed addresses, gateway, DNS servers and similar. Each key becomes a line in the `[Network]` section of the `.network` file, using names from the systemd.network manual. You would fill this in when you switch to systemd-networkd and want DHCP or a static IP on a specific interface. Left empty, the matched interface gets no addresses from this definition. A wrong address, gateway or DNS server can leave the machine unreachable or without internet.

```nix
systemd.network.networks."10-lan".networkConfig.DHCP = "ipv4";
```
