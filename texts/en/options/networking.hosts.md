---
option: networking.hosts
related: networking.extraHosts, networking.hostName, networking.nameservers
rank: 2
---

Your own fixed mappings from IP addresses to names, written to `/etc/hosts`. Use it to give names to machines on your network that have no DNS entry, for example mapping `192.168.1.10` to `nas`, or to block a site by pointing it at `0.0.0.0`. Each entry is an IP address followed by a list of names. Empty by default apart from the standard `localhost` entries NixOS adds. Wrong entries silently send traffic for those names to the wrong place.

```nix
networking.hosts."192.168.1.10" = [ "nas" "nas.home" ];
```
