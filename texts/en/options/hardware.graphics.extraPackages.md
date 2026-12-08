---
option: hardware.graphics.extraPackages
related: hardware.graphics.enable, hardware.graphics.enable32Bit
rank: 3
---

Additional graphics driver packages, typically for hardware video decoding or compute. Examples are `intel-media-driver` for video acceleration on Intel graphics from 2014 onward, `intel-vaapi-driver` for older Intel chips, or OpenCL drivers for GPU computing. Empty by default, so only the basic drivers are installed. Add the right one if videos use a lot of CPU or apps report no hardware acceleration. Only matters when `hardware.graphics.enable` is on.

```nix
hardware.graphics.extraPackages = with pkgs; [ intel-media-driver ];
```
