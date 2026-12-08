---
option: services.sunshine.settings
related: services.sunshine.enable, services.sunshine.applications
rank: 2
---

Sunshine settings written to its configuration file, using the names from the Sunshine documentation, for example `sunshine_name` for the name shown in Moonlight, or `port`. Left empty, you configure Sunshine through its web interface instead. Important: once you set anything here, the web interface can no longer change settings, because NixOS owns the file. Choose one approach: web interface or NixOS configuration.

```nix
services.sunshine.settings.sunshine_name = "living-room-pc";
```
