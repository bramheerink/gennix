---
option: nix.enable
related: nix.settings, nix.gc.automatic
rank: 3
---

Controls whether the Nix package manager itself is installed and running on the system. Nix is what builds and installs everything on NixOS, including the `nixos-rebuild` step that applies your configuration. Leave this on. Turning it off is only meant for special cases such as tiny appliance images that are built elsewhere and never changed on the machine. If you disable it on a normal system, you can no longer install software or apply configuration changes from that machine.

```nix
nix.enable = true;
```
