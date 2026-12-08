---
option: networking.useNetworkd
related: networking.useDHCP, systemd.network.enable, networking.networkmanager.enable
rank: 7
---

Chooses which internal system NixOS uses to turn your network settings into a working connection: the older script-based method (the default) or systemd-networkd. Leave it off unless a guide or your own setup specifically calls for networkd, which is common on servers. Switching changes how interfaces, DHCP and fixed addresses are brought up, so a mistake can leave the machine without network after a rebuild. On a remote server that you can only reach over SSH, that means locking yourself out until you get physical or console access.

```nix
networking.useNetworkd = true;
```
