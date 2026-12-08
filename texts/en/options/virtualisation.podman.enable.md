---
option: virtualisation.podman.enable
related: virtualisation.podman.dockerCompat, virtualisation.podman.defaultNetwork.settings, virtualisation.docker.enable, virtualisation.oci-containers.backend
rank: 9
---

Installs Podman, a tool for running containers: packaged applications that run isolated from the rest of the system. It accepts nearly the same commands as Docker but needs no always-running daemon, and normal users can run containers without root rights. Turn it on if you want to try or develop with containers. Left off, Podman is not installed. On new installs it is also the default engine for containers declared in your configuration.

```nix
virtualisation.podman.enable = true;
```
