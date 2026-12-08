---
option: users.users.<name>.uid
related: users.users.<name>.isNormalUser, users.groups, users.users.<name>.name
rank: 4
---

The numeric user ID of the account, which is what the system really uses to track file ownership. Normally you leave it at `null` and NixOS picks a free number on activation, which then stays the same. Set it when the same user must have the same number on several machines, for example to share files over NFS or with backups. Normal users need a number of 1000 or higher. Changing the ID of an existing account leaves its old files owned by the previous number, so the user can lose access to them.

```nix
users.users.alice.uid = 1000;
```
