---
option: services.libinput.enable
related: services.libinput.touchpad.tapping, services.libinput.touchpad.naturalScrolling, services.xserver.enable
rank: 7
---

libinput is the driver that handles mice, touchpads and other pointing devices on graphical desktops. It is switched on automatically whenever the X server is enabled, and you rarely need to touch it. Under `services.libinput.touchpad` and `services.libinput.mouse` you can adjust things such as tap-to-click, natural scrolling and acceleration. Turning it off on an X11 desktop can leave your touchpad or mouse not working, unless you configure another input driver.

```nix
services.libinput.enable = true;
```
