---
option: virtualisation.waydroid.enable
related: virtualisation.lxc.enable, virtualisation.podman.enable
rank: 6
---

Installs Waydroid, which runs a full Android system in a container so you can use Android apps on your Linux desktop. NixOS also enables LXC containers, adds a background service for the Waydroid container that starts at boot, and trusts its network interface in the firewall. It needs a kernel with Android support built in and a Wayland desktop session to show apps. After enabling, you still run `waydroid init` once to download an Android image. Left off, nothing is installed.

```nix
virtualisation.waydroid.enable = true;
```
