---
option: services.openssh.enable
related: services.openssh.settings.PasswordAuthentication, services.openssh.settings.PermitRootLogin, users.users.<name>.openssh.authorizedKeys.keys, services.openssh.ports
rank: 15
---

Runs the SSH server, which lets you log in to this machine remotely from another computer and copy files with `scp` or `rsync`. Enabling it also opens port 22 in the firewall by default. Turn it on for servers, headless machines, or if you want to manage this computer from elsewhere. Leave it off on a desktop you only use in person, since every open service is a possible way in. When you do enable it, consider key-only logins.

```nix
services.openssh.enable = true;
```
