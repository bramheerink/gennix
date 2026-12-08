---
option: hardware.nvidia.prime.offload.enable
related: hardware.nvidia.prime.nvidiaBusId, hardware.nvidia.prime.intelBusId, hardware.nvidia.prime.amdgpuBusId, hardware.nvidia.powerManagement.finegrained
rank: 6
---

For laptops with two graphics chips: the integrated Intel or AMD chip drives the screen normally, and the NVIDIA card is used only for programs you start on it, saving battery. Off by default. You must also fill in the bus IDs of both chips, `hardware.nvidia.prime.nvidiaBusId` and either `intelBusId` or `amdgpuBusId`, which you can find with `lspci`. Wrong bus IDs can leave you without a working display. `hardware.nvidia.prime.offload.enableOffloadCmd` adds an `nvidia-offload` command to start programs on the NVIDIA card.

```nix
hardware.nvidia.prime.offload.enable = true;
```
