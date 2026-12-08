---
option: services.k3s.enable
related: services.k3s.role, services.k3s.serverAddr, services.k3s.tokenFile, services.k3s.extraFlags
rank: 2
---

k3s is a lightweight version of Kubernetes, the system for running containers across one or more machines. Enabling it runs k3s as a service on this machine, by default as a single-node server that can also run workloads. It is aimed at people who already know Kubernetes; for running a few containers on one computer, Docker or Podman is simpler. Use `services.k3s.role` and `services.k3s.serverAddr` to join several machines into a cluster.

```nix
services.k3s.enable = true;
```
