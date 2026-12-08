---
option: services.openssh.ports
related: services.openssh.openFirewall, services.openssh.enable
rank: 5
---

The network ports the SSH server listens on. The default is the standard port 22. Some people move SSH to another port, like 2222, to reduce the noise of automated login attempts in the logs; it does not make the server much more secure by itself. If you change it, you must connect with `ssh -p <port>`. The firewall follows this setting automatically when `services.openssh.openFirewall` is on.

```nix
services.openssh.ports = [ 2222 ];
```
