---
option: services.openssh.settings.KbdInteractiveAuthentication
related: services.openssh.settings.PasswordAuthentication, users.users.<name>.openssh.authorizedKeys.keys
rank: 3
---

Controls keyboard-interactive login over SSH, a prompt-based method that is commonly used for typing a password or one-time code. It is on by default. When you switch to key-only logins, turn this off together with `PasswordAuthentication`, otherwise password prompts may still be possible through this route. Before disabling it on a remote machine, make sure your SSH key works, or you can lock yourself out.

```nix
services.openssh.settings.KbdInteractiveAuthentication = false;
```
