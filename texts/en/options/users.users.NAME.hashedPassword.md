---
option: users.users.<name>.hashedPassword
related: users.users.<name>.hashedPasswordFile, users.mutableUsers, users.users.<name>.openssh.authorizedKeys.keys
rank: 7
---

The user's password, stored in scrambled (hashed) form rather than in plain text. You create the hash with `mkpasswd` and paste it in. This lets you set a password from your configuration. The hash ends up in the Nix store, which other users on the machine can read, so use a strong password. Left at `null`, no password is set from here. When `users.mutableUsers` is `false`, this value replaces any password changed with `passwd` on every switch, and a wrong or mistyped hash can lock the user out.

```nix
users.users.alice.hashedPassword = "$y$j9T$...";
```
