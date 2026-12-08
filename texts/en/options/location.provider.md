---
option: location.provider
related: location.latitude, location.longitude, services.geoclue2.enable
rank: 6
---

How the system determines your physical location, used by tools such as Redshift or Gammastep that shift the screen color at sunset. With the default `"manual"` you enter coordinates yourself in `location.latitude` and `location.longitude`. With `"geoclue2"`, NixOS turns on the GeoClue service, which estimates your location automatically, for example from nearby Wi-Fi networks. Manual is more private and works offline; GeoClue is convenient if you travel.

```nix
location.provider = "geoclue2";
```
