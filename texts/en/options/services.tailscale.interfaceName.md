---
option: services.tailscale.interfaceName
related: networking.firewall.trustedInterfaces, services.tailscale.enable
rank: 3
---

The name of the network interface Tailscale creates, `tailscale0` by default. You will see it in `ip addr` and can refer to it in firewall rules, for example `networking.firewall.trustedInterfaces`. Change it only if another tool expects a different name. The special value `userspace-networking` runs Tailscale without a real network interface, which is useful in containers but means other programs cannot use the connection directly.

```nix
services.tailscale.interfaceName = "tailscale0";
```
