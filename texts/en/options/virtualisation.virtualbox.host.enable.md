---
option: virtualisation.virtualbox.host.enable
related: users.users.<name>.extraGroups, virtualisation.libvirtd.enable
rank: 5
---

Installs VirtualBox, a popular program for running other operating systems in virtual machines, and loads the kernel modules it needs. It also creates the `vboxusers` group; add your user to it if you want to pass USB devices from your computer into a VM. Turn it on if you are used to VirtualBox or need its VM format. Left off, VirtualBox is not installed. If you only need VMs in general, `virtualisation.libvirtd.enable` is an alternative.

```nix
virtualisation.virtualbox.host.enable = true;
```
