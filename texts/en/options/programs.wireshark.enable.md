---
option: programs.wireshark.enable
related: programs.wireshark.package, users.users.<name>.extraGroups, programs.mtr.enable
rank: 2
---

Installs Wireshark, a tool for capturing and inspecting network traffic, and creates a `wireshark` group. Members of that group can capture traffic without running Wireshark as root. Add your user to the group with `users.users.<name>.extraGroups` and log out and back in. USB capture is off by default. Note this installs the command-line version unless you set `programs.wireshark.package` to `pkgs.wireshark` for the graphical app.

```nix
programs.wireshark.enable = true;
```
