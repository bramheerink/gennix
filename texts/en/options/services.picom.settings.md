---
option: services.picom.settings
related: services.picom.enable, services.picom.backend, services.picom.shadow
rank: 2
---

Extra picom settings written into its configuration file, for anything that has no dedicated NixOS option, such as rounded corners (`corner-radius`) or blur. Names and values follow the picom manual. Left empty, only the settings from the other `services.picom` options are used. An unknown setting is usually ignored or logged as a warning, but an invalid value can stop picom from starting, leaving you without effects.

```nix
services.picom.settings.corner-radius = 8;
```
