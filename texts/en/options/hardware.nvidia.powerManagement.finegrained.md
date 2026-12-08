---
option: hardware.nvidia.powerManagement.finegrained
related: hardware.nvidia.prime.offload.enable, hardware.nvidia.powerManagement.enable
rank: 2
---

On laptops with both an NVIDIA card and integrated Intel or AMD graphics, lets the NVIDIA card switch itself fully off when no program uses it, which can save a lot of battery. Off by default because NVIDIA marks it as experimental. It requires PRIME offload mode (`hardware.nvidia.prime.offload.enable`) and works best on Turing (RTX 20xx) and newer cards. On unsupported hardware it may do nothing or cause the card to fail to wake up.

```nix
hardware.nvidia.powerManagement.finegrained = true;
```
