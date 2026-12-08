---
option: systemd.network.links.<name>.matchConfig
related: systemd.network.links.<name>.linkConfig, systemd.network.networks.<name>.matchConfig, systemd.network.enable
rank: 2
---

Decides which network card a `.link` rule applies to, for example by MAC address or driver. Each key becomes a line in the `[Match]` section, using the names from the systemd.link manual. You need this together with the matching `linkConfig` whenever you write a link rule; otherwise the rule does not know which device to target. Left empty, systemd ignores the rule completely; to really match every card you must say so, for example with `OriginalName = "*"`. Matching the wrong card can rename or reconfigure your main network interface and cut off network access.

```nix
systemd.network.links."10-lan".matchConfig.PermanentMACAddress = "52:54:00:12:34:56";
```
