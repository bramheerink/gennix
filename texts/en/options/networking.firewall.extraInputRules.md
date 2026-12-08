---
option: networking.firewall.extraInputRules
related: networking.nftables.enable, networking.firewall.extraCommands, networking.firewall.allowedTCPPorts
rank: 4
---

Extra nftables rules added to the list of incoming traffic the firewall accepts. Use it for rules the simple port options cannot express, for example allowing a port only from your home network. It only works with the nftables-based firewall, enabled through `networking.nftables.enable`; with the older iptables firewall use `networking.firewall.extraCommands` instead. Empty by default. A syntax error makes the rebuild or firewall start fail, and an overly broad rule can expose services you meant to keep private.

```nix
networking.firewall.extraInputRules = "ip saddr 192.168.1.0/24 tcp dport 8080 accept";
```
