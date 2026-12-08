---
option: security.pam.rssh.enable
related: security.pam.services.<name>.rssh, security.pam.rssh.settings.auth_key_file, programs.ssh.startAgent
rank: 2
---

PAM is the system that checks who you are when you log in or use `sudo`. This makes the pam_rssh module available, which lets you prove your identity with the SSH key in your SSH agent instead of a password, for example for `sudo` on a remote server where your account has no password. It only takes effect for services where you also set `security.pam.services.<name>.rssh`. A wrong key setup can mean you cannot use `sudo`, so keep another way in until you have tested it.

```nix
security.pam.rssh.enable = true;
```
