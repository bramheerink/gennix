---
option: users.users.<name>.group
related: users.groups, users.users.<name>.extraGroups, users.users.<name>.isSystemUser
rank: 5
---

The user's primary group, the group that new files they create belong to by default. For normal users (`isNormalUser = true`) NixOS sets this to `users` automatically, so you rarely need to set it. For system users created for a service, you must set it, often to a group with the same name as the user; NixOS refuses to build the configuration if it is left empty. The group must exist, either built in or declared in `users.groups`.

```nix
users.users.myapp.group = "myapp";
```
