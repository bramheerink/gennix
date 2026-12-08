---
option: programs.ssh.startAgent
related: programs.gnupg.agent.enableSSHSupport, services.gnome.gcr-ssh-agent.enable, services.gnome.gnome-keyring.enable, services.openssh.enable
rank: 7
---

Starts the OpenSSH agent when you log in. The agent keeps your unlocked SSH keys in memory, so after typing the passphrase once (with `ssh-add`) you can connect to servers or push to Git without typing it again. Off by default. GNOME and other desktops that use GNOME Keyring already run their own SSH agent, and NixOS refuses to build if you enable this as well, unless you turn off `services.gnome.gcr-ssh-agent.enable`. It also cannot be combined with `programs.gnupg.agent.enableSSHSupport`.

```nix
programs.ssh.startAgent = true;
```
