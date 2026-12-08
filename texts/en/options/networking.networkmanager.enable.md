---
option: networking.networkmanager.enable
related: users.users.<name>.extraGroups, networking.wireless.networks, networking.hostName
rank: 23
---

Turns on NetworkManager, the service most desktops use to connect to wired networks, Wi-Fi and VPNs, with a network icon and settings in GNOME, KDE and others. It is the easiest choice for laptops. Off by default, but the installer usually enables it on desktop installs. It creates a `networkmanager` group; add your user to it with `users.users.<name>.extraGroups` to change network settings without a password. Do not also list Wi-Fi networks in `networking.wireless.networks`; NetworkManager manages Wi-Fi itself. For the command line, use `nmcli` or `nmtui`.

```nix
networking.networkmanager.enable = true;
```
