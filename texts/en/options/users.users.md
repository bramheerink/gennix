---
option: users.users
related: users.users.<name>.isNormalUser, users.users.<name>.extraGroups, users.mutableUsers, users.groups
rank: 10
---

The list of user accounts NixOS should create or manage, including settings for root. Each entry is named after the account, such as `alice`, and holds things like whether it is a normal person account, its groups, password and shell. The installer usually adds your own account here. Accounts that exist only on the machine are kept as long as `users.mutableUsers` is `true`. Left empty, only system accounts created by NixOS exist, and you may have no account to log in with.

```nix
users.users.alice.isNormalUser = true;
```
