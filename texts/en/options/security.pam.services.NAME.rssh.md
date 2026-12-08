---
option: security.pam.services.<name>.rssh
related: security.pam.rssh.enable, security.pam.rssh.settings.auth_key_file, security.pam.services
rank: 2
---

Turns on SSH-agent authentication for one specific program, for example `sudo`. Then that program accepts a signature from your running SSH agent, including keys stored on a FIDO2 security key, instead of your password. Requires `security.pam.rssh.enable`. Test it in a second terminal before closing your current session: if the agent is not forwarded or the key is not listed, authentication fails, and on a password-less account that can leave you unable to use `sudo`.

```nix
security.pam.services.sudo.rssh = true;
```
