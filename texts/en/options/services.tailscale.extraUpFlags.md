---
option: services.tailscale.extraUpFlags
related: services.tailscale.authKeyFile, services.tailscale.extraSetFlags
rank: 2
---

Extra flags passed to `tailscale up` when NixOS logs in to Tailscale automatically. This only happens when `services.tailscale.authKeyFile` is set; without it the flags are ignored and you run `tailscale up` yourself. Typical uses are `--ssh` or `--advertise-routes=192.168.1.0/24`. Left empty, Tailscale connects with default settings. For settings that should apply every time, `services.tailscale.extraSetFlags` is often the better place.

```nix
services.tailscale.extraUpFlags = [ "--ssh" ];
```
