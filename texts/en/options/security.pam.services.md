---
option: security.pam.services
related: security.pam.services.<name>.rssh, services.fprintd.enable, security.sudo.enable
rank: 2
---

PAM decides how you prove your identity to each program that asks, such as the login screen, `sudo`, the screen locker or `su`. Each entry here is one such program, and you can switch on features per program, like fingerprint login, U2F security keys, or SSH-agent authentication. NixOS already creates entries for everything it installs. Change only what a guide tells you to: a wrong setting can make logging in or `sudo` impossible, which can lock you out of your own machine.

```nix
security.pam.services.sudo.fprintAuth = true;
```
