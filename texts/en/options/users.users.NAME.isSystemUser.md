---
option: users.users.<name>.isSystemUser
related: users.users.<name>.group, users.users.<name>.isNormalUser, users.groups
rank: 4
---

Marks an account as a system account, used to run a service rather than for a person to log in. Such accounts get a user ID below 1000 when none is given and no home directory or login shell by default. Use it when you create a dedicated user for a program or service of your own. Every account needs exactly one of `isSystemUser` or `isNormalUser` set to `true`. System users also need `group` set. Left at `false`, NixOS expects the account to be a normal user instead.

```nix
users.users.myapp.isSystemUser = true;
```
