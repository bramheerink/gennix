---
option: services.displayManager.autoLogin.enable
related: services.displayManager.autoLogin.user, services.displayManager.defaultSession
rank: 2
---

Logs a user straight into the desktop at boot without showing a password prompt. It turns on by itself when you set `services.displayManager.autoLogin.user`, which is required. Convenient for a single-user home PC or a media center. The downside: anyone who can switch on the machine gets your session and files, unless your disk is encrypted. It can also stop GNOME Keyring or KWallet from unlocking automatically, so apps may ask for that password.

```nix
services.displayManager.autoLogin.enable = true;
```
