---
option: programs.gnupg.agent.enableSSHSupport
related: programs.gnupg.agent.enable, programs.ssh.startAgent
rank: 8
---

Lets the GnuPG agent also act as your SSH agent, so SSH keys (including keys stored on a hardware token like a YubiKey) are handled by GPG. It points the `SSH_AUTH_SOCK` variable at the GPG agent and keeps an agent running in every session. It cannot be combined with `programs.ssh.startAgent`; NixOS refuses to build with both on. Leave it off unless you deliberately want GPG to manage your SSH keys.

```nix
programs.gnupg.agent.enableSSHSupport = true;
```
