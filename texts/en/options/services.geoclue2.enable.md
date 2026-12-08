---
option: services.geoclue2.enable
related: services.automatic-timezoned.enable, location.provider
rank: 6
---

Runs GeoClue, a service that tells apps your approximate location, for example for automatic time zones, weather or night-light schedules. It estimates location from nearby Wi-Fi networks or other sources. GNOME and some other desktops enable it for you. Leave it off if no app needs your location, or if you prefer not to share it; apps that rely on it will then ask you to enter a location manually or skip the feature.

```nix
services.geoclue2.enable = true;
```
