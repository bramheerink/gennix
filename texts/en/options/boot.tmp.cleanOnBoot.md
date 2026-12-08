---
option: boot.tmp.cleanOnBoot
related: boot.tmp.useTmpfs
rank: 4
---

Empties the `/tmp` folder each time the computer starts. Programs put short-lived files there, and without cleaning they can pile up over months. The default `false` keeps them across reboots. Turning it on is safe for most people; just do not store anything you want to keep in `/tmp`. An alternative is `boot.tmp.useTmpfs`, which keeps `/tmp` in memory so it is always empty after a reboot. Because files really are deleted, a program that expects its temporary files to survive a restart may lose them.

```nix
boot.tmp.cleanOnBoot = true;
```
