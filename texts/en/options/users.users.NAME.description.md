---
option: users.users.<name>.description
related: users.users.<name>.isNormalUser, users.users.<name>.name
rank: 7
---

A short description of a user account, usually the person's full name, such as "Alice Smith". Login screens and some programs show it instead of the plain user name. It has no effect on permissions or how the account works. Left empty, programs fall back to the user name. The text may not contain colons or line breaks, because it is stored in `/etc/passwd`.

```nix
users.users.alice.description = "Alice Smith";
```
