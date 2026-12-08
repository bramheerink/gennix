---
option: virtualisation.oci-containers.backend
related: virtualisation.oci-containers.containers, virtualisation.podman.enable, virtualisation.docker.enable
rank: 2
---

Which container engine runs the containers you declare under `virtualisation.oci-containers.containers`: `podman` or `docker`. These are containers NixOS starts as system services from your configuration. Podman is the default on systems first installed with NixOS 22.05 or later, Docker on older ones. Change it to `docker` if you already use Docker and want everything in one place. Switching engines on an existing setup means containers start fresh in the other engine, so images and container data stored by the old one are not carried over.

```nix
virtualisation.oci-containers.backend = "docker";
```
