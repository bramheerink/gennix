---
option: users.users.<name>.isNormalUser
related: users.users.<name>.extraGroups, users.users.<name>.isSystemUser, users.users.<name>.home, users.defaultUserShell
rank: 14
---

Marks an account as a real person's account rather than one used by a service. Setting it to `true` does several things at once: puts the user in the `users` group, creates a home directory under `/home`, and gives them the default login shell. This is what you want for yourself and anyone else who logs in. Every account must have exactly one of `isNormalUser` or `isSystemUser` set to `true`, otherwise the configuration will not build. Left at `false`, the account gets no home and no usable login shell.

```nix
users.users.alice.isNormalUser = true;
```
