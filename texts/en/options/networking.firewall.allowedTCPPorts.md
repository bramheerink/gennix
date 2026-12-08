---
option: networking.firewall.allowedTCPPorts
related: networking.firewall.allowedUDPPorts, networking.firewall.enable, networking.firewall.interfaces.<name>.allowedTCPPorts
rank: 17
---

TCP ports on which this machine accepts incoming connections through the firewall. The firewall blocks everything not listed, so if you run a service that others must reach, such as a web server on port `80` and `443`, open its port here. Empty by default, meaning nothing is reachable from outside except what enabled services open themselves; for example SSH opens port 22 on its own. Open only ports you really use, since each one exposes a service to the network.

```nix
networking.firewall.allowedTCPPorts = [ 80 443 ];
```
