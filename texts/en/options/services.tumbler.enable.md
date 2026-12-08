---
option: services.tumbler.enable
related: services.gvfs.enable, programs.thunar.enable
rank: 3
---

Tumbler is a background service that creates thumbnail previews of images, videos and documents for file managers, especially Thunar from the Xfce desktop. Without it, those file managers show generic icons instead of picture previews. Xfce usually turns it on for you; enable it yourself if you use Thunar with another desktop or window manager. It has no effect on file managers that make their own thumbnails.

```nix
services.tumbler.enable = true;
```
