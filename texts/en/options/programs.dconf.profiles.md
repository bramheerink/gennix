---
option: programs.dconf.profiles
related: programs.dconf.enable
rank: 5
---

Lets you set GNOME and GTK app preferences from your NixOS configuration, such as default themes, keyboard layouts or locked-down settings for all users, instead of clicking through settings apps. Each profile is a set of settings; the `user` profile is the one normal users get. Left empty, users simply keep whatever they set themselves. Setting a profile also activates dconf even if `programs.dconf.enable` is off.

```nix
programs.dconf.profiles.user.databases = [ { settings."org/gnome/desktop/interface".color-scheme = "prefer-dark"; } ];
```
