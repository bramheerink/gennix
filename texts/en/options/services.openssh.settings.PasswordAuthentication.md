---
option: services.openssh.settings.PasswordAuthentication
related: users.users.<name>.openssh.authorizedKeys.keys, services.openssh.settings.KbdInteractiveAuthentication, services.openssh.settings.PermitRootLogin
rank: 10
---

Whether people can log in over SSH by typing their account password. It is on by default. Turning it off and using SSH keys instead is the most effective way to stop password-guessing attacks on a machine reachable from the internet. Before you turn it off, add your public key with `users.users.<name>.openssh.authorizedKeys.keys` and test that key login works; otherwise you will be locked out of a remote machine and need physical access to fix it.

```nix
services.openssh.settings.PasswordAuthentication = false;
```
