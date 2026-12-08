---
option: services.emacs.package
related: services.emacs.enable
rank: 2
---

Which Emacs build the background Emacs service uses, and therefore which version `emacsclient` connects to. The default is the standard Emacs from your NixOS release, which is fine for most people. People change it to a variant such as a GTK or Wayland-native build, or to an Emacs bundled with their packages. Has no effect unless `services.emacs.enable` or `services.emacs.install` is on.

```nix
services.emacs.package = pkgs.emacs-pgtk;
```
