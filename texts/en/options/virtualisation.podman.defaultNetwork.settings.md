---
option: virtualisation.podman.defaultNetwork.settings
related: virtualisation.podman.enable, virtualisation.podman.dockerCompat
rank: 3
---

Settings for the default network that Podman containers connect to. The most common change is `dns_enabled = true`, which lets containers on that network find each other by name. Values are passed to Podman's network configuration as-is. Left empty, Podman uses NixOS's base settings for this network, and containers cannot reach each other by name. Only has an effect when Podman is enabled. A wrong setting can stop containers from reaching the network.

```nix
virtualisation.podman.defaultNetwork.settings.dns_enabled = true;
```
