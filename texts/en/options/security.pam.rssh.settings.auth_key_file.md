---
option: security.pam.rssh.settings.auth_key_file
related: security.pam.rssh.enable, users.users.<name>.openssh.authorizedKeys.keys
rank: 2
---

Where pam_rssh looks for the public SSH keys it accepts for authentication. The default uses each requesting user's key file in `/etc/ssh/authorized_keys.d/`, which is where NixOS puts keys you list under `users.users.<name>.openssh.authorizedKeys.keys`. Never point this at a file the user can edit, such as `~/.ssh/authorized_keys`, because then malware could add its own key and gain `sudo`. A wrong path means no key matches and authentication fails.

```nix
security.pam.rssh.settings.auth_key_file = "/etc/ssh/authorized_keys.d/$ruser";
```
