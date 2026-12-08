---
option: programs.kdeconnect.enable
related: programs.kdeconnect.package, networking.firewall.enable
rank: 5
---

Installs KDE Connect, which links your phone and computer over your local network: share files and clipboard, see phone notifications on your desktop, use your phone as a remote control and more. You also need the KDE Connect app on your phone. Enabling it opens network ports 1714 to 1764 in the firewall so the devices can find each other. GNOME users can switch the package to the GSConnect extension instead.

```nix
programs.kdeconnect.enable = true;
```
