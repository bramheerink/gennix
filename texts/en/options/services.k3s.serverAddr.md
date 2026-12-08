---
option: services.k3s.serverAddr
related: services.k3s.role, services.k3s.tokenFile, networking.firewall.allowedTCPPorts
rank: 2
---

The address of an existing k3s server that this machine should join, including scheme and port, usually `https://<ip>:6443`. Leave it empty (the default) on the first or only server; that machine starts its own cluster. Set it on agents and on additional servers. The joining machine also needs the cluster token, and the firewalls on both sides must allow the k3s ports, or the machines will not be able to talk to each other.

```nix
services.k3s.serverAddr = "https://192.168.1.10:6443";
```
