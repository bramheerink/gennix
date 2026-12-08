---
option: services.k3s.extraFlags
related: services.k3s.enable, services.k3s.role
rank: 2
---

Extra command-line flags added when k3s starts, for settings that have no dedicated NixOS option, such as disabling the built-in Traefik ingress or adding extra names to the server certificate. Accepts either one string or a list of strings. Left empty, k3s runs with its normal defaults. A misspelled or unsupported flag will stop the k3s service from starting, so check the k3s documentation for the exact flag names.

```nix
services.k3s.extraFlags = [ "--disable=traefik" ];
```
