---
option: programs.mtr.enable
related: programs.wireshark.enable
rank: 6
---

Installs mtr, a network diagnostic tool that combines ping and traceroute: it shows every hop between you and a server and how much delay or packet loss each one has. NixOS gives it the special network permission it needs, so normal users can run it without `sudo`. Handy when troubleshooting a slow or unreliable connection. Leave it off if you never need it.

```nix
programs.mtr.enable = true;
```
