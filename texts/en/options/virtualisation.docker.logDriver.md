---
option: virtualisation.docker.logDriver
related: virtualisation.docker.enable
rank: 2
---

Where Docker stores the output that containers print. The default, `journald`, sends container logs to the system journal, so you can read them with `journalctl` as well as `docker logs`. Choose `json-file` or `local` to keep logs in files managed by Docker, or one of the network options to send them to a log server. Only has an effect when Docker is enabled. Choosing `none` means container logs are thrown away and `docker logs` shows nothing.

```nix
virtualisation.docker.logDriver = "json-file";
```
