---
option: services.tailscale.extraSetFlags
related: services.tailscale.extraUpFlags, services.tailscale.useRoutingFeatures
rank: 3
---

Extra flags passed to `tailscale set` whenever the Tailscale service starts, so settings such as `--advertise-exit-node` or `--ssh` are applied declaratively instead of being typed by hand. Left empty, nothing is changed and whatever you set manually stays in effect. A flag that Tailscale does not recognize makes that step fail, so the setting is not applied. Check `tailscale set --help` for valid flags.

```nix
services.tailscale.extraSetFlags = [ "--advertise-exit-node" ];
```
