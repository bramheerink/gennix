---
option: networking.wireless.enable
related: networking.wireless.networks, networking.networkmanager.enable
rank: 6
---

Turns on wpa_supplicant, the background program that connects to Wi-Fi networks. Used on its own, it is the bare-bones way to get Wi-Fi: you list your networks and passwords in `networking.wireless.networks` and the machine joins them. Most desktop and laptop users use NetworkManager instead, which gives you a Wi-Fi menu and turns this option on by itself to use wpa_supplicant behind the scenes, so do not set it to `false` there. NixOS refuses NetworkManager together with networks listed under `networking.wireless.networks`. If you use it alone without listing networks, nothing will connect.

```nix
networking.wireless.enable = true;
```
