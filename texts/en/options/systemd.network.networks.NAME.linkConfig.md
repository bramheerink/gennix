---
option: systemd.network.networks.<name>.linkConfig
related: systemd.network.networks.<name>.matchConfig, systemd.network.networks.<name>.networkConfig, systemd.network.enable
rank: 9
---

Per-network settings for the interface that a `.network` file configures, such as MTU, whether the link is required for being online, or whether it should be left unmanaged. Each key becomes a line in the `[Link]` section of the `.network` file, using names from the systemd.network manual. This only has an effect when systemd-networkd manages your network. Left empty, systemd uses its normal defaults, which suit most machines. Wrong values, such as a bad MTU or marking the link unmanaged, can make network traffic fail or hang.

```nix
systemd.network.networks."10-lan".linkConfig.RequiredForOnline = "routable";
```
