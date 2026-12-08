---
option: hardware.graphics.enable32Bit
related: hardware.graphics.enable, programs.steam.enable
rank: 8
---

Also installs 32-bit graphics drivers on a 64-bit system. Many games, Steam itself, and Windows programs run through Wine are 32-bit and will fail to start or show errors about OpenGL without these. Off by default. Turn it on if you play games or use Wine; enabling `programs.steam.enable` does this for you. It costs some extra disk space and has no effect unless `hardware.graphics.enable` is also on.

```nix
hardware.graphics.enable32Bit = true;
```
