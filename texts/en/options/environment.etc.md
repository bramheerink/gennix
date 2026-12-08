---
option: environment.etc
related: environment.systemPackages, environment.variables
rank: 4
---

Lets you place configuration files in `/etc` from your NixOS configuration, for programs that NixOS has no dedicated option for. Each entry names a file and gives its text or a source file, and you can set ownership and permissions. Empty by default apart from what other modules add. Files created this way are managed by NixOS and are replaced on every rebuild, so do not edit them by hand. Overwriting an important system file, such as anything PAM or login related, can lock you out of the machine.

```nix
environment.etc."myapp/config.ini".text = "[main]\nverbose = true\n";
```
