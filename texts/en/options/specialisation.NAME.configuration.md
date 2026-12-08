---
option: specialisation.<name>.configuration
related: specialisation.<name>.inheritParentConfig, boot.loader.systemd-boot.enable
rank: 4
---

Defines an alternative version of your system that shows up as an extra entry in the boot menu. Inside it you put any normal NixOS settings, which are added on top of your main configuration. Typical uses are a gaming mode with the Nvidia driver, a version with a different desktop, or a low-power setup. Each specialisation is built in full every rebuild, so it adds build time and disk space. Your normal boot entry is unaffected.

```nix
specialisation.gaming.configuration = { services.xserver.videoDrivers = [ "nvidia" ]; };
```
