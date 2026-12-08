---
option: services.fail2ban.enable
related: services.fail2ban.jails, services.openssh.enable, networking.firewall.enable
rank: 2
---

Runs fail2ban, which watches login attempts and temporarily blocks internet addresses that fail too often, for example bots guessing SSH passwords. NixOS includes an SSH rule by default, and you can add rules for other services. It is useful on any machine reachable from the internet. Be aware it can also block you if you mistype your password several times; you then have to wait or connect from another address.

```nix
services.fail2ban.enable = true;
```
