---
option: security.run0.enable
related: security.sudo.enable, security.polkit.enable
rank: 5
---

Enables `run0`, systemd's alternative to `sudo` for running commands as administrator. Instead of a special privileged program it asks systemd to start the command, with permission checked through polkit, which it turns on. You can use it alongside `sudo`. Leave it off unless you want to try it. Before replacing `sudo` entirely, make sure `run0` works for your user, or you may end up with no working way to get administrator rights.

```nix
security.run0.enable = true;
```
