---
option: services.openssh.settings.X11Forwarding
related: services.openssh.enable
rank: 3
---

Whether graphical X11 programs started over SSH (with `ssh -X`) may show their windows on your local screen. It is off by default. Turn it on if you want to run a graphical program on a remote machine and see it locally; it only works with X11 apps and the remote side needs X11 libraries. Leaving it off is safer, because a forwarded display gives the remote machine some access to your local session.

```nix
services.openssh.settings.X11Forwarding = true;
```
