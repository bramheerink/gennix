---
option: system.stateVersion
related: system.autoUpgrade.enable, virtualisation.oci-containers.backend
rank: 40
---

Records which NixOS release you first installed on this machine. It is not the version you are running and it does not control upgrades. Some modules use it to keep old data formats and defaults working, for example database storage or which container backend is the default. The installer sets it for you; leave it at that value even after upgrading NixOS. Changing it without reading the release notes can make services such as databases switch to new data locations or formats and fail to start or appear to lose data.

```nix
system.stateVersion = "25.05";
```
