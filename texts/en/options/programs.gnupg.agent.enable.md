---
option: programs.gnupg.agent.enable
related: programs.gnupg.agent.enableSSHSupport, programs.gnupg.agent.pinentryPackage, programs.browserpass.enable
rank: 10
---

Starts the GnuPG agent for each user session. The agent remembers your GPG key passphrase for a while, so you do not have to type it for every signature or decryption. You need it if you sign Git commits, use the `pass` password manager or encrypt files with GPG. It starts automatically when a GPG tool needs it. Leave it off if you do not use GPG; nothing else is affected.

```nix
programs.gnupg.agent.enable = true;
```
