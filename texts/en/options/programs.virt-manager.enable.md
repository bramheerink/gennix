---
option: programs.virt-manager.enable
related: virtualisation.libvirtd.enable, users.users.<name>.extraGroups
rank: 5
---

Installs Virtual Machine Manager, a graphical app for creating and running virtual machines, for example to try another operating system. It is preset to connect to the system's virtualization service. This option installs only the app; the virtualization service itself comes from `virtualisation.libvirtd.enable`, and your user typically needs to be in the `libvirtd` group. Without those, the app opens but cannot create or start machines.

```nix
programs.virt-manager.enable = true;
```
