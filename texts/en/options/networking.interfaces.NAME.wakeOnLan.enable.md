---
option: networking.interfaces.<name>.wakeOnLan.enable
related: networking.interfaces.<name>.useDHCP
rank: 2
---

Enables Wake-on-LAN for this wired network interface, so the computer can be switched on remotely by sending it a special "magic packet" over the network. Useful for home servers or desktops you want to start from another machine. Off by default. The feature must usually also be enabled in the computer's BIOS or UEFI settings, and generally works only over Ethernet, not Wi-Fi. Enabling it can slightly increase power use while the computer is off.

```nix
networking.interfaces.enp3s0.wakeOnLan.enable = true;
```
