---
option: networking.firewall.extraCommands
related: networking.firewall.extraStopCommands, networking.firewall.extraInputRules, networking.firewall.enable
rank: 3
---

Extra shell commands, usually `iptables` rules, that run when the firewall starts, just before the final rule that rejects unwanted traffic. Use it for rules the simple port options cannot express, such as allowing a port only from one IP address. It only works with the older iptables-based firewall, not when `networking.nftables.enable` is on. Empty by default. A typing error can make the firewall fail to start, and a wrong rule can block your own SSH connection on a remote machine.

```nix
networking.firewall.extraCommands = "iptables -A nixos-fw -p tcp -s 192.168.1.0/24 --dport 8080 -j nixos-fw-accept";
```
