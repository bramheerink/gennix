---
option: services.k3s.role
related: services.k3s.enable, services.k3s.serverAddr, services.k3s.tokenFile, services.k3s.clusterInit
rank: 2
---

Whether this machine is a k3s `server` (the control plane that manages the cluster, which by default also runs containers) or an `agent` (a worker that only runs containers and takes orders from a server). The default `server` gives you a complete standalone cluster on one machine. Choose `agent` for extra machines joining an existing cluster; an agent also needs `services.k3s.serverAddr` and a token (`services.k3s.token` or `services.k3s.tokenFile`). Without them NixOS only warns during the rebuild, but the agent cannot join any cluster.

```nix
services.k3s.role = "agent";
```
