---
option: services.avahi.enable
related: services.avahi.nssmdns4, services.printing.enable, services.avahi.openFirewall
rank: 8
---

Runs Avahi, which lets devices on your local network find each other without setup, using names ending in `.local`. It is what makes network printers, file shares, Chromecasts and similar devices appear automatically, and lets other machines reach yours as `hostname.local`. It opens UDP port 5353 in the firewall by default. To let your own programs resolve `.local` names, also enable `services.avahi.nssmdns4`. Leave it off on servers that do not need it.

```nix
services.avahi.enable = true;
```
