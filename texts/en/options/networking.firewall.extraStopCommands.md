---
option: networking.firewall.extraStopCommands
related: networking.firewall.extraCommands, networking.firewall.enable
rank: 3
---

Extra shell commands that run when the firewall stops or reloads, right after NixOS removes its own rules. They are meant to undo what you added in `networking.firewall.extraCommands`, so old rules do not pile up each time the firewall restarts. Only works with the iptables-based firewall. Empty by default. A failing command can leave the firewall in a half-configured state, which may block or allow more traffic than intended, including your own remote access.

```nix
networking.firewall.extraStopCommands = "iptables -D INPUT -p tcp --dport 8080 -j ACCEPT || true";
```
