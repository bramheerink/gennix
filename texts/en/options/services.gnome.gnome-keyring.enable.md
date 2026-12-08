---
option: services.gnome.gnome-keyring.enable
related: programs.ssh.startAgent, services.desktopManager.gnome.enable
rank: 6
---

Runs GNOME Keyring, which stores passwords, Wi-Fi keys and app login tokens in an encrypted vault that unlocks when you log in. Many apps, such as browsers, email clients and VS Code, use it to remember credentials. GNOME enables it automatically. With other desktops or window managers, apps may keep asking for passwords or fail to save logins without it. It is also set up to unlock with your login password.

```nix
services.gnome.gnome-keyring.enable = true;
```
