---
option: systemd.network.networks.<name>.routes
related: systemd.network.networks.<name>.networkConfig, systemd.network.networks.<name>.matchConfig, systemd.network.enable
rank: 6
---

Extra routes for an interface managed by systemd-networkd, telling the system where to send traffic for certain destinations, such as a default gateway or a route to another subnet. Each entry becomes a `[Route]` section in the `.network` file. You only need this when DHCP does not provide the routes, for example with a static IP setup or a special network layout. Left empty, only routes from DHCP or other settings are used. A wrong gateway or destination can send traffic nowhere and make the machine unreachable over the network.

```nix
systemd.network.networks."10-lan".routes = [ { Gateway = "192.168.1.1"; } ];
```
