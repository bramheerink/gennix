---
option: virtualisation.docker.enable
related: users.users.<name>.extraGroups, virtualisation.docker.logDriver, virtualisation.podman.enable, virtualisation.oci-containers.backend
rank: 12
---

Installs Docker and runs its background daemon, so you can run containers: packaged apps that run isolated from the rest of the system. It also creates the `docker` group; users in that group can use the `docker` command without `sudo`. Turn it on if you develop with containers or run apps distributed as Docker images. By default the daemon starts at boot. Left off, Docker is not available. Note that membership in the `docker` group is effectively root access, so only add trusted users.

```nix
virtualisation.docker.enable = true;
```
