---
option: documentation.nixos.enable
related: documentation.enable, documentation.man.enable, documentation.doc.enable
rank: 5
---

Installs the NixOS manual and related documentation on your machine, including the `configuration.nix(5)` man page that lists every option and the `nixos-help` command that opens the manual in a browser. It is on by default, which is useful when you are offline or learning. Turning it off saves some disk space and noticeably speeds up rebuilds, because the option documentation no longer has to be generated each time. Other documentation, like man pages for programs, is controlled separately.

```nix
documentation.nixos.enable = false;
```
