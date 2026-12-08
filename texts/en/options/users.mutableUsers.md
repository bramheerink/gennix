---
option: users.mutableUsers
related: users.users.<name>.hashedPassword, users.users.<name>.hashedPasswordFile, users.users.<name>.openssh.authorizedKeys.keys
rank: 9
---

Decides whether user accounts can also be changed by hand with commands like `useradd` and `passwd`. With the default `true`, NixOS adds the users from your configuration but keeps accounts and passwords you change on the machine. With `false`, your configuration is the only source: users and passwords not declared there are reset or removed on every switch. That is good for reproducible servers but risky: if no user has a password or SSH key in the configuration, you can lock yourself out completely.

```nix
users.mutableUsers = false;
```
