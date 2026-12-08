---
option: networking.hostName
related: networking.domain, networking.hosts, networking.networkmanager.enable
rank: 26
---

The name of this computer, shown in your terminal prompt and used to identify it on the local network. The default is `"nixos"`. Pick something short and recognizable, like `"laptop"` or `"office-pc"`. It may contain only letters, digits, hyphens and underscores, without dots or a domain part. Leave it empty to take the name from your network's DHCP server. Changing it can affect tools that refer to the machine by name, such as SSH or Nix flake configurations.

```nix
networking.hostName = "laptop";
```
