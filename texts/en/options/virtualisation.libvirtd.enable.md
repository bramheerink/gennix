---
option: virtualisation.libvirtd.enable
related: programs.virt-manager.enable, users.users.<name>.extraGroups, virtualisation.virtualbox.host.enable
rank: 6
---

Installs and runs libvirt with QEMU, the standard toolkit for running virtual machines on Linux, managed with tools like `virsh` or the graphical virt-manager. It also creates the `libvirtd` group; add your user to it to manage VMs without `sudo`. Turn it on if you want to run Windows or other Linux systems in a VM. Left off, these tools have no daemon to talk to. For the graphical manager, also enable `programs.virt-manager.enable`.

```nix
virtualisation.libvirtd.enable = true;
```
