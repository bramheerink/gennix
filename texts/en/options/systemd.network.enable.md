---
option: systemd.network.enable
related: systemd.network.networks, networking.useNetworkd, networking.networkmanager.enable
rank: 6
---

Turns on systemd-networkd, a background service that configures network interfaces (addresses, DHCP, bridges, VLANs) from files you define under `systemd.network.networks`. It is popular on servers. Desktops usually use NetworkManager instead, and running both on the same interfaces causes conflicts. Enabling it without any network definitions, or with a wrong one, can leave the machine without network access, which on a remote server means you can no longer reach it.

```nix
systemd.network.enable = true;
```
