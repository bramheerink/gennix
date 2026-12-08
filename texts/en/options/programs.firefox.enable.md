---
option: programs.firefox.enable
related: programs.firefox.policies, programs.firefox.preferences, environment.systemPackages
rank: 12
---

Installs the Firefox web browser in a way that lets NixOS also manage its settings, such as browser policies, preferences, language packs and extensions for all users. If you just want Firefox, adding it here or as a regular package both work; this option is the way to go when you want to configure it from your NixOS configuration. Left off, Firefox is not installed unless your desktop or package list adds it.

```nix
programs.firefox.enable = true;
```
