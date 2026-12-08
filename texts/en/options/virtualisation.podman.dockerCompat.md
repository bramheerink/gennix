---
option: virtualisation.podman.dockerCompat
related: virtualisation.podman.enable, virtualisation.docker.enable, virtualisation.podman.defaultNetwork.settings
rank: 8
---

Adds a `docker` command that actually runs Podman. This is handy when you follow tutorials or use scripts written for Docker but prefer Podman, which works without a background daemon. Most everyday commands like `docker run` and `docker ps` work the same. It cannot be combined with `virtualisation.docker.enable`, because both would provide the `docker` command. Left off, you type `podman` instead. Only works when Podman is enabled.

```nix
virtualisation.podman.dockerCompat = true;
```
