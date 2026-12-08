---
option: users.users.<name>.hashedPasswordFile
related: users.users.<name>.hashedPassword, users.mutableUsers, users.users.<name>.openssh.authorizedKeys.keys
rank: 2
---

Path to a file that holds the user's password hash, one line produced by `mkpasswd`. Unlike `hashedPassword`, the hash does not end up in the world-readable Nix store, which makes this the safer choice, especially with secrets tools. The file is read every time the configuration is activated. Left at `null`, no password is set this way. If the file is missing, empty or wrong when the system activates, the user may end up without a working password and be locked out.

```nix
users.users.alice.hashedPasswordFile = "/etc/nixos/secrets/alice-password";
```
