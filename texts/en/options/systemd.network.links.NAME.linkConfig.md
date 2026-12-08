---
option: systemd.network.links.<name>.linkConfig
related: systemd.network.links.<name>.matchConfig, systemd.network.enable, networking.useNetworkd
rank: 2
---

Low-level settings for a network card itself, such as its interface name, MAC address or MTU, applied by systemd when the device appears. Each key you set becomes a line in the `[Link]` section of a `.link` file, so the names must match the systemd.link manual exactly. Most people never touch this; it is mainly used to give a network card a stable, friendly name. Left empty, the card keeps the name and settings the kernel and systemd pick. A wrong name or MTU can leave the machine without network access, which matters a lot if you manage it remotely.

```nix
systemd.network.links."10-lan".linkConfig.Name = "lan0";
```
