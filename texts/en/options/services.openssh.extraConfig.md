---
option: services.openssh.extraConfig
related: services.openssh.settings.PasswordAuthentication, services.openssh.settings.PermitRootLogin, services.openssh.enable
rank: 3
---

Raw lines added to the SSH server's configuration file, sshd_config, for settings that have no NixOS option, such as `Match` blocks that apply rules to specific users. Left empty, nothing extra is added. This is risky: a typo or conflicting line can stop the SSH server from starting, and a wrong rule can lock you out of a remote machine you can only reach over SSH. Prefer the `services.openssh.settings` options where possible and keep a second way in while testing.

```nix
services.openssh.extraConfig = "Match User backup\n  ForceCommand internal-sftp";
```
