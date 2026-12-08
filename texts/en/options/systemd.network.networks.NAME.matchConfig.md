---
option: systemd.network.networks.<name>.matchConfig
related: systemd.network.networks.<name>.networkConfig, systemd.network.networks.<name>.linkConfig, systemd.network.enable, networking.useNetworkd
rank: 9
---

Decides which network interface a systemd-networkd network definition applies to, usually by interface name such as `enp3s0` or a pattern like `en*`. Each key becomes a line in the `[Match]` section of the `.network` file. Every network definition needs this, otherwise it is not clear which interface to configure. Only relevant if you use systemd-networkd instead of the default scripted networking or NetworkManager. Matching the wrong interface, or none at all, leaves your real network card unconfigured, which can cut off network access to the machine.

```nix
systemd.network.networks."10-lan".matchConfig.Name = "enp3s0";
```
