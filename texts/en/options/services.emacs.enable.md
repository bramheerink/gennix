---
option: services.emacs.enable
related: services.emacs.package, services.emacs.defaultEditor, services.emacs.install
rank: 2
---

Starts Emacs in the background as a per-user service when you log in, so files open instantly with `emacsclient` instead of waiting for Emacs to start each time. Leave it off if you do not use Emacs, or if you prefer starting it normally. To also make Emacs the default editor for programs like Git, see `services.emacs.defaultEditor`. The Emacs version comes from `services.emacs.package`.

```nix
services.emacs.enable = true;
```
