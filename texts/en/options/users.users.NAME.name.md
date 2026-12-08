---
option: users.users.<name>.name
related: users.users.<name>.description, users.users.<name>.uid
rank: 3
---

The login name of the account. Normally you do not set this, because NixOS uses the name of the entry itself: `users.users.alice` creates the user `alice`. You only need it when the login name should differ from the entry name, for example if it contains characters that are awkward in Nix. Changing it on an existing account effectively creates a new user, and the old account's home directory and files are not renamed with it.

```nix
users.users.alice.name = "alice";
```
