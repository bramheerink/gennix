---
option: hardware.graphics.enable
related: hardware.graphics.enable32Bit, hardware.graphics.extraPackages, services.xserver.videoDrivers
rank: 11
---

Installs the drivers that let programs use your graphics card for drawing, so desktops, games and video players run smoothly instead of falling back to slow software rendering. It also enables hardware video decoding where supported. Enabling the X server or a display manager, and therefore most desktop environments, turns this on for you. The NVIDIA driver does not, so set it yourself when using NVIDIA, and on minimal setups such as a Wayland compositor started by hand, if graphics feel slow or programs complain about missing OpenGL or Vulkan.

```nix
hardware.graphics.enable = true;
```
