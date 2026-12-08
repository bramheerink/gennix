---
option: users.users.<name>.openssh.authorizedKeys.keys
related: services.openssh.enable, services.openssh.settings.PasswordAuthentication, users.users.<name>.hashedPassword
rank: 13
---

Public SSH keys that are allowed to log in as this user, pasted as text lines starting with something like `ssh-ed25519`. This is the safest way to log in remotely without a password. Only public keys belong here, never the private key. You also need the SSH server enabled. Left empty, only keys in the user's own `~/.ssh/authorized_keys` file work. On servers where password login is turned off, a missing or wrong key here can lock you out of remote access entirely.

```nix
users.users.alice.openssh.authorizedKeys.keys = [ "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExampleKeyOnly alice@laptop" ];
```
