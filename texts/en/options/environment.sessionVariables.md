---
option: environment.sessionVariables
related: environment.variables, environment.shellAliases
rank: 2
---

Environment variables set for every user right at login, before any shell or desktop starts. Because they are set so early, they also reach graphical programs started from the desktop, which plain shell variables often do not. Typical uses are `EDITOR`, `MOZ_ENABLE_WAYLAND`, or `NIXOS_OZONE_WL` to make Electron apps use Wayland. Empty by default. A list value is joined with colons, as for search paths. Changes only take effect after you log out and back in.

```nix
environment.sessionVariables.NIXOS_OZONE_WL = "1";
```
